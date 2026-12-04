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
 */
@Component
public class RoadCatalog {

    private final RoadRepository roadRepository;
    private volatile Map<String, Road> cache;

    public RoadCatalog(RoadRepository roadRepository) {
        this.roadRepository = roadRepository;
    }

    public List<Road> all() {
        return new ArrayList<>(cache().values());
    }

    public Road get(String featureId) {
        Road road = cache().get(featureId);
        if (road == null) {
            throw ApiException.invalid("道路要素不存在：" + featureId);
        }
        return road;
    }

    public Road find(String featureId) {
        return cache().get(featureId);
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
        cache();
    }

    private Map<String, Road> cache() {
        Map<String, Road> value = cache;
        if (value == null) {
            synchronized (this) {
                value = cache;
                if (value == null) {
                    Map<String, Road> loaded = new LinkedHashMap<>();
                    for (Road road : roadRepository.findAllByOrderBySortNoAsc()) {
                        loaded.put(road.getFeatureId(), road);
                    }
                    cache = loaded;
                    value = loaded;
                }
            }
        }
        return value;
    }
}
