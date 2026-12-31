package svc

import (
	"context"
	"encoding/json"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"roadoccupy.local/server/internal/config"
	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
	"roadoccupy.local/server/internal/project"
)

// MapSnapshotService 源系统地图资源的「拉一次、存库、以后读库」。
//
// 拉取顺序照着源系统自己的逻辑：登录拿令牌 → 读版本元数据 → 读预览图元数据并下载 →
// 读矢量（polygons/polylines/points）。结果投影后用一次事务写进
// map_snapshot / map_snapshot_feature / map_snapshot_picture，运行时不再依赖外网。
type MapSnapshotService struct {
	cfg         *config.Config
	credentials *CredentialService
	client      *SourceMapClient
	sourceMap   *SourceMapService
	store       *data.Store
	roads       *RoadCatalog

	mu     sync.Mutex
	caches map[string]*DbSnapshot // 按项目标识隔离快照缓存
}

// DbSnapshot 库里快照的只读视图。
type DbSnapshot struct {
	Site     *core.MapSiteVO
	Roads    []*core.Road
	CacheKey string
}

func NewMapSnapshotService(cfg *config.Config, credentials *CredentialService, client *SourceMapClient,
	sourceMap *SourceMapService, store *data.Store) *MapSnapshotService {
	return &MapSnapshotService{
		cfg:         cfg,
		credentials: credentials,
		client:      client,
		sourceMap:   sourceMap,
		store:       store,
	}
}

// SetRoads 注入路段目录（两者互相引用，构造后再接线）。
func (s *MapSnapshotService) SetRoads(roads *RoadCatalog) { s.roads = roads }

// Current 当前快照；库里还没有同步过时返回 nil。
func (s *MapSnapshotService) Current(ctx context.Context) *DbSnapshot {
	code := project.Code(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.caches != nil {
		if cached := s.caches[code]; cached != nil {
			return cached
		}
	}
	row, err := s.currentRow(ctx)
	if err != nil || row == nil {
		return nil
	}
	loaded, err := s.load(ctx, row)
	if err != nil {
		log.Printf("读取地图快照失败 snapshot=%d：%v", row.ID, err)
		return nil
	}
	if s.caches == nil {
		s.caches = make(map[string]*DbSnapshot)
	}
	s.caches[code] = loaded
	return loaded
}

// Invalidate 清空内存缓存（同步完成后调用）。
func (s *MapSnapshotService) Invalidate() {
	s.mu.Lock()
	s.caches = nil
	s.mu.Unlock()
}

// RefreshDerivedRoads 手动分段等 road 表变化后刷新内存缓存（快照、源地图与道路目录），
// 让下一次读取地图 / 道路时使用新的分段道路替换原始道路。
func (s *MapSnapshotService) RefreshDerivedRoads(ctx context.Context) {
	s.Invalidate()
	s.sourceMap.Invalidate()
	if s.roads != nil {
		s.roads.Refresh(ctx)
	}
}

func (s *MapSnapshotService) currentRow(ctx context.Context) (*data.SnapshotRow, error) {
	var row *data.SnapshotRow
	err := s.store.Read(ctx, func(ex data.Ex) error {
		loaded, err := data.CurrentSnapshot(ctx, ex, s.cfg.Integration.MapSystemCode)
		row = loaded
		return err
	})
	return row, err
}

func (s *MapSnapshotService) load(ctx context.Context, row *data.SnapshotRow) (*DbSnapshot, error) {
	roads := make([]*core.Road, 0, 128)
	parcels := make([]*Parcel, 0, 128)
	derived := make([]*core.Road, 0)
	err := s.store.Read(ctx, func(ex data.Ex) error {
		roadFeatures, err := data.SnapshotFeatures(ctx, ex, row.ID, "ROAD")
		if err != nil {
			return err
		}
		for _, feature := range roadFeatures {
			road := &core.Road{
				FeatureID:      feature.FeatureID,
				Name:           feature.FeatureID,
				Area:           "中部",
				RoadType:       "ROAD",
				PointsJSON:     feature.GeometryJSON,
				SourceGeometry: strValue(feature.SourceGeometry),
			}
			if feature.Name != nil {
				road.Name = *feature.Name
			}
			if feature.Area != nil {
				road.Area = *feature.Area
			}
			if feature.LengthM != nil {
				road.LengthM = *feature.LengthM
			}
			if feature.WidthM != nil {
				road.WidthM = *feature.WidthM
			}
			if feature.AllowHalf != nil {
				road.AllowHalf = *feature.AllowHalf
			}
			if feature.SortNo != nil {
				road.SortNo = *feature.SortNo
			}
			roads = append(roads, road)
		}

		// 建筑名标签：库里存着每栋楼投影后的面坐标，读出来算「落在楼内的锚点」，
		// 不需要为了改标签样式重新从源系统同步一次。
		parcelFeatures, err := data.SnapshotFeatures(ctx, ex, row.ID, "PARCEL")
		if err != nil {
			return err
		}
		for _, feature := range parcelFeatures {
			projected := ParseJSONPoints(feature.GeometryJSON)
			if len(projected) < 3 {
				continue
			}
			parcel := &Parcel{
				Name:      strValue(feature.Name),
				Projected: projected,
			}
			if feature.SourceID != nil {
				parcel.SourceID = *feature.SourceID
			}
			if feature.ZIndex != nil {
				parcel.ZIndex = *feature.ZIndex
			}
			parcels = append(parcels, parcel)
		}
		// 跨片区道路已按片区边界打断为分段道路（road.parent_feature_id 非空），
		// 读取时用分段替换原始道路：每段只归属一个片区，名称仍与原道路一致。
		segments, err := data.DerivedRoads(ctx, ex)
		if err != nil {
			return err
		}
		derived = segments
		return nil
	})
	if err != nil {
		return nil, err
	}

	// 库里烘焙的路名可能还是旧版兜底名「场内道路 N」：读出面的坐标后按同一套
	// 空间绑定规则重命名一次，不用重新从源系统同步也能生效（road_naming.go）。
	BindFallbackRoadNames(roads, parcels, row.ViewW)

	if len(derived) > 0 {
		byParent := make(map[string][]*core.Road, len(derived))
		for _, segment := range derived {
			byParent[segment.ParentFeatureID] = append(byParent[segment.ParentFeatureID], segment)
		}
		expanded := make([]*core.Road, 0, len(roads)+len(derived))
		for _, road := range roads {
			segments := byParent[road.FeatureID]
			if len(segments) == 0 {
				expanded = append(expanded, road)
				continue
			}
			for _, segment := range segments {
				// 分段名称 / 所属区域始终跟随原始道路（名称保持同一个）
				segment.Name = road.Name
				if strings.TrimSpace(road.Area) != "" {
					segment.Area = road.Area
				}
				expanded = append(expanded, segment)
			}
		}
		roads = expanded
	}

	labels := LabelsOf(BuildingLabels(parcels, row.ViewW, row.ViewH))
	if labels == nil {
		labels = make([]core.MapLabelVO, 0)
	}
	features := Features(roads)
	if features == nil {
		features = make([]core.MapFeatureVO, 0)
	}
	version := "v6"
	if row.VersionName != nil && *row.VersionName != "" {
		version = *row.VersionName
	}
	site := &core.MapSiteVO{
		Version:     version,
		Generator:   "v6-db",
		ProjectName: projectSiteName(ctx),
		UpdatedAt:   core.Stamp(row.FetchedAt.Time),
		Base: &core.MapBaseVO{
			Kind:    "svg",
			ViewBox: "0 0 " + itoa(row.ViewW) + " " + itoa(row.ViewH),
			Content: row.BaseSvg,
		},
		Features: features,
		Labels:   labels,
	}
	cacheKey := strconv.FormatInt(row.ID, 10) + "-" + row.FetchedAt.Time.Format("20060102150405")
	return &DbSnapshot{Site: site, Roads: roads, CacheKey: cacheKey}, nil
}

// Status 当前快照概要；没有快照返回 nil。
func (s *MapSnapshotService) Status(ctx context.Context) (*core.MapSnapshotVO, error) {
	row, err := s.currentRow(ctx)
	if err != nil || row == nil {
		return nil, err
	}
	picture, err := s.pictureOf(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	vo := s.toVO(row)
	if picture != nil {
		vo.PictureName = picture.PictureName
		bytes := picture.ByteSize
		vo.PictureBytes = &bytes
	}
	return &vo, err
}

// Version 当前地图快照的轻量版本信息（只读主表，不加载要素与预览图 BLOB）。
func (s *MapSnapshotService) Version(ctx context.Context) (*core.MapVersionVO, error) {
	row, err := s.currentRow(ctx)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return &core.MapVersionVO{}, nil
	}
	fetched := row.FetchedAt
	return &core.MapVersionVO{SnapshotID: row.ID, UpdatedAt: &fetched}, nil
}

// CurrentFetchedAt 当前快照的同步时间；没有快照返回 nil。
func (s *MapSnapshotService) CurrentFetchedAt(ctx context.Context) *core.Timestamp {
	row, err := s.currentRow(ctx)
	if err != nil || row == nil {
		return nil
	}
	fetched := row.FetchedAt
	return &fetched
}

// Picture 当前快照的预览截图；没有则 nil。
func (s *MapSnapshotService) Picture(ctx context.Context) (*data.PictureRow, error) {
	row, err := s.currentRow(ctx)
	if err != nil || row == nil {
		return nil, err
	}
	return s.pictureOf(ctx, row.ID)
}

// PictureFor 指定快照的预览截图；没有或不属于当前项目则 nil（管理台查看历史版本预览图）。
func (s *MapSnapshotService) PictureFor(ctx context.Context, snapshotID int64) (*data.PictureRow, error) {
	if snapshotID <= 0 {
		return nil, nil
	}
	var row *data.SnapshotRow
	err := s.store.Read(ctx, func(ex data.Ex) error {
		loaded, err := data.FindSnapshotByID(ctx, ex, snapshotID)
		row = loaded
		return err
	})
	if err != nil || row == nil {
		return nil, err
	}
	return s.pictureOf(ctx, snapshotID)
}

// History 历史快照列表（按 id 倒序，最多 10 条），便于回滚。
func (s *MapSnapshotService) History(ctx context.Context) ([]core.MapSnapshotVO, error) {
	list := make([]core.MapSnapshotVO, 0, 10)
	err := s.store.Read(ctx, func(ex data.Ex) error {
		rows, err := data.SnapshotHistory(ctx, ex, s.cfg.Integration.MapSystemCode)
		if err != nil {
			return err
		}
		for _, row := range rows {
			list = append(list, s.toVO(row))
		}
		return nil
	})
	return list, err
}

// Sync 从源系统完整拉一次并写库。任何一步失败都抛异常，事务回滚，旧快照仍是当前版本。
func (s *MapSnapshotService) Sync(ctx context.Context, operator string) (*core.MapSnapshotVO, error) {
	conf := s.cfg.Integration
	systemCode := conf.MapSystemCode
	versionID := conf.MapVersionID

	credential, err := s.credentials.Resolve(ctx, systemCode, operator, "map-sync")
	if err != nil {
		return nil, err
	}
	session, err := s.client.Open(credential)
	if err != nil {
		return nil, err
	}
	version := s.client.Version(session, versionID)
	pictureInfo := s.client.Picture(session, versionID)
	raw, err := s.client.FetchWithSession(session)
	if err != nil {
		return nil, err
	}
	projection, err := Project(raw)
	if err != nil {
		return nil, err
	}

	var pictureBytes []byte
	contentType := "image/png"
	if pictureInfo != nil {
		downloaded, err := s.client.Image(session, pictureInfo)
		if err != nil {
			// 预览图只是留档，下载失败不该让整次同步失败
			log.Printf("预览图下载失败，仅同步矢量：%v", err)
		} else {
			pictureBytes = downloaded
			contentType = sniffContentType(downloaded)
		}
	}

	now := time.Now()
	row := &data.SnapshotRow{
		SystemCode:   systemCode,
		ProjectID:    conf.MapProjectID,
		VersionID:    versionID,
		VersionName:  strPointer("v" + strconv.FormatInt(versionID, 10)),
		FetchedAt:    core.Timestamp{Time: now},
		ViewW:        projection.ViewW,
		ViewH:        projection.ViewH,
		BaseSvg:      projection.SVG,
		PolygonCount: projection.PolygonCount,
		LineCount:    projection.LineCount,
		PointCount:   projection.PointCount,
		RoadCount:    len(projection.Roads),
		Current:      true,
		CreatedAt:    core.Timestamp{Time: now},
	}
	if version != nil {
		if version.ProjectID != "" {
			row.ProjectID = version.ProjectID
		}
		if version.VersionName != "" {
			row.VersionName = strPointer(version.VersionName)
		}
		row.VersionDesc = truncate(version.Description, 255)
		row.SourceUpdatedAt = parseSourceTime(version.UpdatedAt)
	}

	var snapshotID int64
	features := make([]data.FeatureRow, 0, len(projection.Roads)+len(projection.Parcels)+len(projection.Points))
	sortNo := 1
	for _, road := range projection.Roads {
		sourceID := parseSourceID(road.FeatureID)
		name := road.Name
		area := road.Area
		lengthM := road.LengthM
		widthM := road.WidthM
		allowHalf := road.AllowHalf
		features = append(features, data.FeatureRow{
			FeatureID:      road.FeatureID,
			FeatureType:    "ROAD",
			SourceID:       &sourceID,
			Name:           &name,
			GeometryJSON:   road.PointsJSON,
			SourceGeometry: strPointer(road.SourceGeometry),
			LengthM:        &lengthM,
			WidthM:         &widthM,
			AllowHalf:      &allowHalf,
			Area:           &area,
			SortNo:         intPointer(sortNo),
		})
		sortNo++
	}
	for _, parcel := range projection.Parcels {
		sourceID := parcel.SourceID
		name := parcel.Name
		zIndex := parcel.ZIndex
		features = append(features, data.FeatureRow{
			FeatureID:      "B" + strconv.FormatInt(parcel.SourceID, 10),
			FeatureType:    "PARCEL",
			SourceID:       &sourceID,
			Name:           &name,
			GeometryJSON:   PointsJSON(parcel.Projected),
			SourceGeometry: strPointer(parcel.Source),
			ZIndex:         &zIndex,
			SortNo:         intPointer(sortNo),
		})
		sortNo++
	}
	for _, point := range projection.Points {
		sourceID := point.SourceID
		name := point.Name
		pointType := point.Type
		features = append(features, data.FeatureRow{
			FeatureID:      "P" + strconv.FormatInt(point.SourceID, 10),
			FeatureType:    "POINT",
			SourceID:       &sourceID,
			Name:           &name,
			GeometryJSON:   "[" + fmtNum(point.PX) + "," + fmtNum(point.PY) + "]",
			SourceGeometry: strPointer(fmtNum(point.Lng) + "," + fmtNum(point.Lat)),
			ZIndex:         &pointType,
			SortNo:         intPointer(sortNo),
		})
		sortNo++
	}

	var districtSummary []string
	err = s.store.Write(ctx, func(ex data.Ex) error {
		if err := data.ClearCurrentSnapshot(ctx, ex, systemCode); err != nil {
			return err
		}
		id, err := data.InsertSnapshot(ctx, ex, row)
		if err != nil {
			return err
		}
		snapshotID = id
		for index := range features {
			features[index].SnapshotID = id
		}
		if err := data.InsertSnapshotFeatures(ctx, ex, features); err != nil {
			return err
		}
		if pictureBytes != nil {
			pictureRow := &data.PictureRow{
				SnapshotID:      id,
				SourcePictureID: &pictureInfo.PictureID,
				PictureName:     truncate(pictureInfo.Name, 255),
				ContentType:     contentType,
				ByteSize:        len(pictureBytes),
				Content:         pictureBytes,
				FetchedAt:       core.Timestamp{Time: time.Now()},
			}
			if err := data.InsertSnapshotPicture(ctx, ex, pictureRow); err != nil {
				return err
			}
		}
		// 把源系统道路写进 road 表：occupy_segment.feature_id 上有指向 road 的外键，
		// 源系统的 L 开头路 id 只有在 road 表存在，劳务端才提交得了占道单
		for _, road := range projection.Roads {
			if err := data.UpsertRoad(ctx, ex, road); err != nil {
				return err
			}
		}
		// 片区边界（之前画好的片区，区域范围不变）按最新地图道路重算道路范围：
		// 旧地图的 feature_id 可能已不存在 / 新地图新增了道路，避免片区道路范围失效
		summary, err := s.refreshDistrictRoads(ctx, ex, projection.Roads, row.ViewW, now)
		if err != nil {
			return err
		}
		districtSummary = summary
		return nil
	})
	if err != nil {
		return nil, err
	}

	s.Invalidate()
	s.sourceMap.Invalidate()
	if s.roads != nil {
		s.roads.Refresh(ctx)
	}
	log.Printf("地图资源已入库：snapshot=%d 版本=%s 地块=%d 路线=%d 点位=%d 截图=%dB",
		snapshotID, strValue(row.VersionName), projection.PolygonCount, projection.LineCount,
		projection.PointCount, len(pictureBytes))
	log.Printf("road 表已同步 %d 条源系统道路", len(projection.Roads))
	if len(districtSummary) > 0 {
		log.Printf("片区道路已按最新地图重算：%s", strings.Join(districtSummary, "、"))
	}
	return s.Status(ctx)
}

func (s *MapSnapshotService) pictureOf(ctx context.Context, snapshotID int64) (*data.PictureRow, error) {
	var picture *data.PictureRow
	err := s.store.Read(ctx, func(ex data.Ex) error {
		loaded, err := data.SnapshotPicture(ctx, ex, snapshotID)
		picture = loaded
		return err
	})
	return picture, err
}

func (s *MapSnapshotService) toVO(row *data.SnapshotRow) core.MapSnapshotVO {
	viewW := row.ViewW
	viewH := row.ViewH
	polygons := row.PolygonCount
	lines := row.LineCount
	points := row.PointCount
	roads := row.RoadCount
	return core.MapSnapshotVO{
		ID:              row.ID,
		SystemCode:      row.SystemCode,
		ProjectID:       row.ProjectID,
		VersionID:       row.VersionID,
		VersionName:     row.VersionName,
		VersionDesc:     row.VersionDesc,
		SourceUpdatedAt: row.SourceUpdatedAt,
		FetchedAt:       core.Stamp(row.FetchedAt.Time),
		ViewWidth:       &viewW,
		ViewHeight:      &viewH,
		PolygonCount:    &polygons,
		LineCount:       &lines,
		PointCount:      &points,
		RoadCount:       &roads,
	}
}

/* -------------------------------- 辅助 -------------------------------- */

// ParseJSONPoints 解析库里的面坐标（[[x,y],...]），整数值被解析成整数也能兼容。
func ParseJSONPoints(raw string) [][2]float64 {
	out := make([][2]float64, 0, 64)
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return out
	}
	decoder := json.NewDecoder(strings.NewReader(trimmed))
	decoder.UseNumber()
	var pairs [][]json.Number
	if err := decoder.Decode(&pairs); err != nil {
		return out
	}
	for _, pair := range pairs {
		if len(pair) < 2 {
			continue
		}
		x, errX := pair[0].Float64()
		y, errY := pair[1].Float64()
		if errX != nil || errY != nil {
			continue
		}
		out = append(out, [2]float64{x, y})
	}
	return out
}

func truncate(value string, maxLength int) *string {
	if value == "" {
		return nil
	}
	runes := []rune(value)
	if len(runes) <= maxLength {
		return strPointer(value)
	}
	return strPointer(string(runes[:maxLength]))
}

func parseSourceID(featureID string) int64 {
	if len(featureID) < 2 {
		return 0
	}
	value, err := strconv.ParseInt(featureID[1:], 10, 64)
	if err != nil {
		return 0
	}
	return value
}

// parseSourceTime 兼容带时区（2026-05-20T12:00:00+08:00）与本地时间两种写法。
func parseSourceTime(iso string) *core.Timestamp {
	if iso == "" {
		return nil
	}
	if parsed, err := time.Parse(time.RFC3339, iso); err == nil {
		// 对应 OffsetDateTime.toLocalDateTime()：保留原时区下的墙上时间
		return core.Stamp(parsed.In(parsed.Location()))
	}
	if parsed, err := time.Parse("2006-01-02T15:04:05", iso); err == nil {
		return core.Stamp(parsed)
	}
	if parsed, err := time.Parse("2006-01-02T15:04:05.999999999", iso); err == nil {
		return core.Stamp(parsed)
	}
	return nil
}

// sniffContentType 按文件头判断图片类型，源系统只返回 PNG/JPEG。
func sniffContentType(bytes []byte) string {
	if len(bytes) > 3 && bytes[0] == 0xFF && bytes[1] == 0xD8 {
		return "image/jpeg"
	}
	return "image/png"
}

func intPointer(value int) *int {
	copied := value
	return &copied
}
