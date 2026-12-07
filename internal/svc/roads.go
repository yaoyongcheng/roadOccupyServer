package svc

import (
	"context"
	"strings"
	"sync"

	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
)

// roadSet 有序道路集合：Java 侧用 LinkedHashMap，遍历顺序即 sort_no 顺序，
// 总图 roads 数组的顺序对外可见，因此这里必须同时保留列表与索引。
type roadSet struct {
	list []*core.Road
	byID map[string]*core.Road
}

func newRoadSet(roads []*core.Road) *roadSet {
	set := &roadSet{list: roads, byID: make(map[string]*core.Road, len(roads))}
	for _, road := range roads {
		set.byID[road.FeatureID] = road
	}
	return set
}

// RoadCatalog 道路要素缓存：场内道路基本不变，启动后首次访问加载。
//
// 优先级与 Java 侧 RoadCatalog 一致：库里的地图快照 → 源系统实时拉取 → 本地 road 表（设计稿）。
// 旧表只作为「名称字典」兜底，保证历史单据的路段名仍能显示。
type RoadCatalog struct {
	store     *data.Store
	sourceMap *SourceMapService
	snapshots *MapSnapshotService

	mu      sync.Mutex
	current *roadSet

	legacyMu     sync.Mutex
	legacy       *roadSet
	legacyLoaded bool

	storedKeys string
	stored     *roadSet

	sourceVer uint64
	sourceSet *roadSet
}

func NewRoadCatalog(store *data.Store, sourceMap *SourceMapService, snapshots *MapSnapshotService) *RoadCatalog {
	return &RoadCatalog{store: store, sourceMap: sourceMap, snapshots: snapshots}
}

// All 全部道路（当前数据源），顺序与源数据一致。
func (c *RoadCatalog) All(ctx context.Context) []*core.Road {
	return c.load(ctx).list
}

// Get 取道路，不存在时抛「道路要素不存在」（对应 Java 的 ApiException.invalid）。
func (c *RoadCatalog) Get(ctx context.Context, featureID string) (*core.Road, error) {
	road, err := c.Find(ctx, featureID)
	if err != nil {
		return nil, err
	}
	if road == nil {
		return nil, core.Invalid("道路要素不存在：" + featureID)
	}
	return road, nil
}

// Find 先查当前数据源，再回退本地旧表。
func (c *RoadCatalog) Find(ctx context.Context, featureID string) (*core.Road, error) {
	if road, ok := c.load(ctx).byID[featureID]; ok {
		return road, nil
	}
	legacy, err := c.legacyCache(ctx)
	if err != nil {
		return nil, err
	}
	if road, ok := legacy.byID[featureID]; ok {
		return road, nil
	}
	return nil, nil
}

// IDsByName 按名称模糊匹配道路 id，供列表关键字搜索使用。
func (c *RoadCatalog) IDsByName(ctx context.Context, keyword string) ([]string, error) {
	ids := make([]string, 0)
	needle := strings.ToLower(strings.TrimSpace(keyword))
	if needle == "" {
		return ids, nil
	}
	for _, road := range c.load(ctx).list {
		if strings.Contains(strings.ToLower(road.Name), needle) {
			ids = append(ids, road.FeatureID)
		}
	}
	return ids, nil
}

// Refresh 清空缓存（同步快照后调用，保证下一次读到新数据）。
func (c *RoadCatalog) Refresh(ctx context.Context) {
	c.mu.Lock()
	c.current = nil
	c.stored = nil
	c.storedKeys = ""
	c.sourceSet = nil
	c.sourceVer = 0
	c.mu.Unlock()

	c.legacyMu.Lock()
	c.legacy = nil
	c.legacyLoaded = false
	c.legacyMu.Unlock()

	_ = c.load(ctx)
}

func (c *RoadCatalog) legacyCache(ctx context.Context) (*roadSet, error) {
	c.legacyMu.Lock()
	defer c.legacyMu.Unlock()
	if c.legacyLoaded {
		return c.legacy, nil
	}
	roads, err := c.readRoadTable(ctx)
	if err != nil {
		return nil, err
	}
	c.legacy = newRoadSet(roads)
	c.legacyLoaded = true
	return c.legacy, nil
}

func (c *RoadCatalog) readRoadTable(ctx context.Context) ([]*core.Road, error) {
	var roads []*core.Road
	err := c.store.Read(ctx, func(ex data.Ex) error {
		loaded, err := data.AllRoads(ctx, ex)
		roads = loaded
		return err
	})
	return roads, err
}

// load 返回当前生效的道路集合（带缓存，对应 Java 的 cache() 优先级）。
func (c *RoadCatalog) load(ctx context.Context) *roadSet {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.current != nil {
		return c.current
	}

	if stored := c.snapshots.Current(ctx); stored != nil {
		if c.stored == nil || c.storedKeys != stored.CacheKey {
			c.stored = newRoadSet(stored.Roads)
			c.storedKeys = stored.CacheKey
		}
		return c.stored
	}

	if snapshot := c.sourceMap.Snapshot(ctx); snapshot != nil {
		if c.sourceSet == nil || c.sourceVer != snapshot.Version {
			c.sourceSet = newRoadSet(snapshot.Roads)
			c.sourceVer = snapshot.Version
		}
		return c.sourceSet
	}

	c.legacyMu.Lock()
	if c.legacyLoaded && c.legacy != nil {
		c.current = c.legacy
		c.legacyMu.Unlock()
		return c.current
	}
	c.legacyMu.Unlock()

	// 读旧表失败时返回空集合：页面仍可打开，只是没有路段可选（与 Java 回退意图一致）
	roads, err := c.readRoadTable(ctx)
	if err != nil {
		empty := newRoadSet(make([]*core.Road, 0))
		c.current = empty
		return empty
	}
	c.legacyMu.Lock()
	c.legacy = newRoadSet(roads)
	c.legacyLoaded = true
	c.legacyMu.Unlock()
	c.current = c.legacy
	return c.current
}
