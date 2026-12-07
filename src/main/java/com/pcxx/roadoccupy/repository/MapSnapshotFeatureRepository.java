package com.pcxx.roadoccupy.repository;

import java.util.List;

import org.springframework.data.jpa.repository.JpaRepository;

import com.pcxx.roadoccupy.domain.entity.MapSnapshotFeature;

public interface MapSnapshotFeatureRepository extends JpaRepository<MapSnapshotFeature, Long> {

    List<MapSnapshotFeature> findBySnapshotIdOrderBySortNoAsc(Long snapshotId);

    List<MapSnapshotFeature> findBySnapshotIdAndFeatureTypeOrderBySortNoAsc(Long snapshotId, String featureType);
}
