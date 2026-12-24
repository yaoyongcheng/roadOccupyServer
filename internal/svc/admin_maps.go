package svc

import (
	"context"
	"log"
	"strconv"
	"time"

	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
)

/* -------------------------------- 地图管理 -------------------------------- */

// MapConfig 地图当前状态：当前版本概要、源系统配置、版本总数与最近一次更新记录。
func (s *AdminService) MapConfig(ctx context.Context) (*core.AdminMapConfigVO, error) {
	conf := s.cfg.Integration
	current, err := s.snapshots.Status(ctx)
	if err != nil {
		return nil, err
	}
	vo := &core.AdminMapConfigVO{
		SystemCode:             conf.MapSystemCode,
		ProjectID:              conf.MapProjectID,
		VersionID:              conf.MapVersionID,
		APIBase:                conf.MapAPIBase,
		CacheSeconds:           conf.MapCacheSeconds,
		FailureCooldownSeconds: conf.MapFailureCooldownSecond,
		Current:                current,
	}
	err = s.store.Read(ctx, func(ex data.Ex) error {
		total, err := data.CountMapSnapshots(ctx, ex, conf.MapSystemCode)
		if err != nil {
			return err
		}
		vo.TotalVersions = total
		latest, err := data.LatestMapSyncRecord(ctx, ex)
		if err != nil {
			return err
		}
		if latest != nil {
			record := mapSyncRecordVO(latest)
			vo.LastSync = &record
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return vo, nil
}

// MapVersions 地图版本列表（快照历史，最新在前，含当前生效标记与预览图信息）。
func (s *AdminService) MapVersions(ctx context.Context) ([]core.AdminMapVersionVO, error) {
	list := make([]core.AdminMapVersionVO, 0, 16)
	err := s.store.Read(ctx, func(ex data.Ex) error {
		rows, err := data.ListMapVersions(ctx, ex, s.cfg.Integration.MapSystemCode)
		if err != nil {
			return err
		}
		for _, row := range rows {
			list = append(list, mapVersionVO(row))
		}
		return nil
	})
	return list, err
}

// MapUpdates 地图更新记录（分页，最新在前）。
func (s *AdminService) MapUpdates(ctx context.Context, page, size int) (*core.PageResult[core.MapSyncRecordVO], error) {
	var (
		rows  []*data.MapSyncRecordRow
		total int64
	)
	err := s.store.Read(ctx, func(ex data.Ex) error {
		loaded, count, err := data.MapSyncRecords(ctx, ex, page, size)
		rows, total = loaded, count
		return err
	})
	if err != nil {
		return nil, err
	}
	items := make([]core.MapSyncRecordVO, 0, len(rows))
	for _, row := range rows {
		items = append(items, mapSyncRecordVO(row))
	}
	result := core.NewPage(items, page, size, total)
	return &result, nil
}

// SyncMap 触发一次源系统地图同步，并把成功 / 失败结果写入更新记录。
//
// 同步失败时旧快照仍保持当前版本（MapSnapshotService.Sync 事务回滚），
// 更新记录用独立的短超时上下文落库，避免请求上下文取消导致失败原因丢失。
func (s *AdminService) SyncMap(ctx context.Context, operator *core.Principal) (*core.AdminMapSyncResultVO, error) {
	conf := s.cfg.Integration
	started := time.Now()
	snapshot, syncErr := s.snapshots.Sync(ctx, operator.Account)
	finished := time.Now()
	duration := int(finished.Sub(started).Milliseconds())
	if duration < 0 {
		duration = 0
	}
	versionID := conf.MapVersionID
	record := &data.MapSyncRecordRow{
		SystemCode:   conf.MapSystemCode,
		Status:       core.MapSyncSuccess,
		VersionID:    &versionID,
		OperatorID:   &operator.ID,
		OperatorName: operator.Name,
		DurationMs:   duration,
		StartedAt:    started,
		FinishedAt:   &finished,
	}
	if syncErr != nil {
		log.Printf("管理台地图更新失败 operator=%s：%v", operator.Account, syncErr)
		record.Status = core.MapSyncFailed
		record.Message = adminSyncErrorMessage(syncErr)
	} else if snapshot != nil {
		snapshotVersionID := snapshot.VersionID
		record.VersionID = &snapshotVersionID
		record.VersionName = snapshot.VersionName
		snapshotID := snapshot.ID
		record.SnapshotID = &snapshotID
		record.Message = "地图已更新至 " + snapshotVersionText(snapshot)
	} else {
		record.Message = "地图已更新"
	}

	recordCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var recordID int64
	if err := s.store.Write(recordCtx, func(ex data.Ex) error {
		id, err := data.InsertMapSyncRecord(recordCtx, ex, record)
		recordID = id
		return err
	}); err != nil {
		log.Printf("写地图更新记录失败：%v", err)
		if syncErr == nil {
			return nil, err
		}
	} else {
		record.ID = recordID
	}

	if syncErr != nil {
		return nil, syncErr
	}
	return &core.AdminMapSyncResultVO{Snapshot: snapshot, Record: mapSyncRecordVO(record)}, nil
}

/* -------------------------------- 内部辅助 -------------------------------- */

func mapVersionVO(row *data.MapVersionRow) core.AdminMapVersionVO {
	return core.AdminMapVersionVO{
		ID:              row.ID,
		SystemCode:      row.SystemCode,
		ProjectID:       row.ProjectID,
		VersionID:       row.VersionID,
		VersionName:     row.VersionName,
		VersionDesc:     row.VersionDesc,
		SourceUpdatedAt: row.SourceUpdatedAt,
		FetchedAt:       core.Stamp(row.FetchedAt.Time),
		ViewWidth:       row.ViewW,
		ViewHeight:      row.ViewH,
		PolygonCount:    row.PolygonCount,
		LineCount:       row.LineCount,
		PointCount:      row.PointCount,
		RoadCount:       row.RoadCount,
		Current:         row.Current,
		PictureName:     row.PictureName,
		PictureBytes:    row.PictureBytes,
	}
}

func mapSyncRecordVO(row *data.MapSyncRecordRow) core.MapSyncRecordVO {
	vo := core.MapSyncRecordVO{
		ID:           row.ID,
		SystemCode:   row.SystemCode,
		Status:       row.Status,
		StatusLabel:  core.MapSyncStatusLabel(row.Status),
		VersionID:    row.VersionID,
		VersionName:  row.VersionName,
		SnapshotID:   row.SnapshotID,
		OperatorName: row.OperatorName,
		Message:      row.Message,
		DurationMs:   row.DurationMs,
		StartedAt:    core.Timestamp{Time: row.StartedAt},
	}
	if row.FinishedAt != nil {
		vo.FinishedAt = core.Stamp(*row.FinishedAt)
	}
	return vo
}

// snapshotVersionText 版本展示文本：优先版本名，没有时用 v + 版本号。
func snapshotVersionText(snapshot *core.MapSnapshotVO) string {
	if snapshot.VersionName != nil && *snapshot.VersionName != "" {
		return *snapshot.VersionName
	}
	return "v" + strconv.FormatInt(snapshot.VersionID, 10)
}

// adminSyncErrorMessage 更新失败时给管理台展示的提示，不暴露底层数据库 / 网络细节。
func adminSyncErrorMessage(err error) string {
	if apiErr, ok := err.(*core.ApiError); ok {
		return apiErr.Message
	}
	if IsSourceUnavailable(err) {
		return "源系统暂时不可用，请稍后重试"
	}
	return "地图更新失败，请稍后重试"
}
