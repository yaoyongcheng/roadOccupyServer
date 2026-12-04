package com.pcxx.roadoccupy.repository;

import java.util.List;
import java.util.Optional;

import org.springframework.data.jpa.repository.JpaRepository;

import com.pcxx.roadoccupy.domain.entity.Road;

public interface RoadRepository extends JpaRepository<Road, String> {

    List<Road> findAllByOrderBySortNoAsc();

    Optional<Road> findByFeatureId(String featureId);
}
