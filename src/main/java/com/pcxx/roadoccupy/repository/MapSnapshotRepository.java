package com.pcxx.roadoccupy.repository;

import java.util.List;
import java.util.Optional;

import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;

import com.pcxx.roadoccupy.domain.entity.MapSnapshot;

public interface MapSnapshotRepository extends JpaRepository<MapSnapshot, Long> {

    Optional<MapSnapshot> findFirstBySystemCodeAndCurrentTrueOrderByIdDesc(String systemCode);

    List<MapSnapshot> findTop10BySystemCodeOrderByIdDesc(String systemCode);

    /** 同步前把旧快照标记为非当前，保证同一系统只有一条 current。 */
    @Modifying
    @Query("update MapSnapshot s set s.current = false where s.systemCode = :code and s.current = true")
    int clearCurrent(@Param("code") String systemCode);
}
