package com.pcxx.roadoccupy.service;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

import org.springframework.stereotype.Component;

import com.pcxx.roadoccupy.common.ApiException;
import com.pcxx.roadoccupy.domain.entity.Road;
import com.pcxx.roadoccupy.repository.RoadRepository;

/**
 * 道路要素缓存：场内道路基本不变，启动后首次访问加载，避免每次拼装 VO 都查库。
 * <p>
 * 数据优先来自源系统（武汉楚能二期项目 v6）的实时快照；源系统不可用时回退本地
 * {@code road} 表里的设计稿数据，保证页面不会因为外部系统故障而打不开。
 */
@Component
public class RoadCatalog {

    private final RoadRepository roadRepository;
    private final SourceMapService sourceMapService;
    private final MapSnapshotService mapSnapshotService;

    private volatile Map<String, Road> cache;
    private volatile SourceMapService.Snapshot sourceSnapshot;
    private volatile Map<String, Road> sourceCache;
    private volatile MapSnapshotService.DbSnapshot storedSnapshot;
    private volatile Map<String, Road> storedCache;

    public RoadCatalog(RoadRepository roadRepository, SourceMapService sourceMapService,
            MapSnapshotService mapSnapshotService) {
        this.roadRepository = roadRepository;
        this.sourceMapService = sourceMapService;
        this.mapSnapshotService = mapSnapshotService;
    }

    public List<Road> all() {
        return new ArrayList<>(cache().values());
    }

    public Road get(String featureId) {
        Road road = find(featureId);
        if (road == null) {
            throw ApiException.invalid("道路要素不存在：" + featureId);
        }
        return road;
    }

    /**
     * 先查当前数据源，再回退本地旧表。
     * <p>
     * 旧表（设计稿 25 条路）已经不参与地图渲染，但历史单据的路段名要能显示，
     * 因此只作为「名称字典」兜底，新单据一律使用源系统的 L 开头 id。
     */
    public Road find(String featureId) {
        Road road = cache().get(featureId);
        if (road != null) {
            return road;
        }
        return legacyCache().get(featureId);
    }

    /** 按名称模糊匹配道路 id，供列表关键字搜索使用。 */
    public List<String> idsByName(String keyword) {
        List<String> ids = new ArrayList<>();
        if (keyword == null || keyword.trim().isEmpty()) {
            return ids;
        }
        String needle = keyword.trim().toLowerCase();
        for (Road road : cache().values()) {
            if (road.getName().toLowerCase().contains(needle)) {
                ids.add(road.getFeatureId());
            }
        }
        return ids;
    }

    public void refresh() {
        this.cache = null;
        this.legacy = null;
        this.sourceCache = null;
        this.sourceSnapshot = null;
        this.storedCache = null;
        this.storedSnapshot = null;
        cache();
    }

    /** 本地旧表（设计稿），仅在源道路里找不到该 id 时用于名称回退。 */
    private volatile Map<String, Road> legacy;

    private Map<String, Road> legacyCache() {
        Map<String, Road> value = legacy;
        if (value == null) {
            synchronized (this) {
                value = legacy;
                if (value == null) {
                    Map<String, Road> loaded = new LinkedHashMap<>();
                    for (Road road : roadRepository.findAllByOrderBySortNoAsc()) {
                        loaded.put(road.getFeatureId(), road);
                    }
                    legacy = loaded;
                    value = loaded;
                }
            }
        }
        return value;
    }

    private Map<String, Road> cache() {
        // 优先级与 MapService 一致：库里快照 → 源系统实时 → 本地旧表
        MapSnapshotService.DbSnapshot stored = mapSnapshotService.current();
        if (stored != null) {
            Map<String, Road> value = storedCache;
            if (value == null || storedSnapshot != stored) {
                synchronized (this) {
                    if (storedCache == null || storedSnapshot != stored) {
                        Map<String, Road> loaded = new LinkedHashMap<>();
                        for (Road road : stored.roads) {
                            loaded.put(road.getFeatureId(), road);
                        }
                        storedSnapshot = stored;
                        storedCache = loaded;
                    }
                    value = storedCache;
                }
            }
            return value;
        }
        SourceMapService.Snapshot snapshot = sourceMapService.snapshot();
        if (snapshot != null) {
            Map<String, Road> source = sourceCache;
            if (source == null || sourceSnapshot != snapshot) {
                synchronized (this) {
                    if (sourceCache == null || sourceSnapshot != snapshot) {
                        Map<String, Road> loaded = new LinkedHashMap<>();
                        for (Road road : snapshot.roads) {
                            loaded.put(road.getFeatureId(), road);
                        }
                        sourceSnapshot = snapshot;
                        sourceCache = loaded;
                    }
                    source = sourceCache;
                }
            }
            return source;
        }
        Map<String, Road> value = legacyCache();
        cache = value;
        return value;
    }
}
