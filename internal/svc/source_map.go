package svc

import (
	"context"
	"log"
	"sync"
	"time"

	"roadoccupy.local/server/internal/config"
	"roadoccupy.local/server/internal/core"
)

// SourceMapService 源系统 v6 地图的实时视图（带内存缓存）。
//
// 只负责「拉取 + 投影 + 缓存」；投影算法在 Project，与数据库快照同步共用。
// 优先使用库里已有的快照（见 MapSnapshotService），这里作为快照缺失或过期时的兜底。
type SourceMapService struct {
	cfg         *config.Config
	credentials *CredentialService
	client      *SourceMapClient

	mu           sync.Mutex
	cache        *SourceSnapshot
	loadedAt     time.Time
	failureUntil time.Time
	generation   uint64
}

// SourceSnapshot 一次源地图快照：底图 + 道路要素，全部在内存里，不写库。
type SourceSnapshot struct {
	Site    *core.MapSiteVO
	Roads   []*core.Road
	Version uint64
}

func NewSourceMapService(cfg *config.Config, credentials *CredentialService,
	client *SourceMapClient) *SourceMapService {
	return &SourceMapService{cfg: cfg, credentials: credentials, client: client}
}

// Current 源地图快照；源系统不可用或无凭据时返回 nil。
func (s *SourceMapService) Snapshot(ctx context.Context) *SourceSnapshot {
	conf := s.cfg.Integration
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if s.cache != nil && now.Sub(s.loadedAt) < time.Duration(conf.MapCacheSeconds)*time.Second {
		return s.cache
	}
	if now.Before(s.failureUntil) {
		return nil
	}
	loaded, err := s.build(ctx)
	if err != nil {
		s.failureUntil = time.Now().Add(time.Duration(conf.MapFailureCooldownSecond) * time.Second)
		log.Printf("源系统地图不可用，回退本地底图：%v", err)
		return nil
	}
	s.generation++
	loaded.Version = s.generation
	s.cache = loaded
	s.loadedAt = time.Now()
	s.failureUntil = time.Time{}
	return loaded
}

// Invalidate 同步写库后让实时缓存失效，下一次读取直接用库里的新快照。
func (s *SourceMapService) Invalidate() {
	s.mu.Lock()
	s.cache = nil
	s.loadedAt = time.Time{}
	s.failureUntil = time.Time{}
	s.mu.Unlock()
}

func (s *SourceMapService) build(ctx context.Context) (*SourceSnapshot, error) {
	systemCode := s.cfg.Integration.MapSystemCode
	credential, err := s.credentials.Resolve(ctx, systemCode, "system", "map-live")
	if err != nil {
		return nil, err
	}
	raw, err := s.client.Fetch(credential)
	if err != nil {
		return nil, err
	}
	projection, err := Project(raw)
	if err != nil {
		return nil, err
	}

	site := &core.MapSiteVO{
		Version:     "v6",
		Generator:   "v6-live",
		ProjectName: projectSiteName(ctx),
		UpdatedAt:   core.Stamp(time.Now()),
		Base: &core.MapBaseVO{
			Kind:    "svg",
			ViewBox: "0 0 " + itoa(projection.ViewW) + " " + itoa(projection.ViewH),
			Content: projection.SVG,
		},
		Features: Features(projection.Roads),
		Labels:   LabelsOf(projection.Labels),
	}
	if site.Features == nil {
		site.Features = make([]core.MapFeatureVO, 0)
	}
	if site.Labels == nil {
		site.Labels = make([]core.MapLabelVO, 0)
	}
	log.Printf("源系统 v6 地图已转换：地块 %d、道路 %d、点位 %d、视口 400×%d",
		projection.PolygonCount, len(projection.Roads), projection.PointCount, projection.ViewH)
	return &SourceSnapshot{Site: site, Roads: projection.Roads}, nil
}
