package com.pcxx.roadoccupy.repository;

import java.util.Optional;

import org.springframework.data.jpa.repository.JpaRepository;

import com.pcxx.roadoccupy.domain.entity.MapSnapshotPicture;

public interface MapSnapshotPictureRepository extends JpaRepository<MapSnapshotPicture, Long> {

    Optional<MapSnapshotPicture> findFirstBySnapshotIdOrderByIdDesc(Long snapshotId);
}
