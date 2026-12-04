package com.pcxx.roadoccupy.repository;

import java.util.List;
import java.util.Optional;

import org.springframework.data.jpa.repository.EntityGraph;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.JpaSpecificationExecutor;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;

import com.pcxx.roadoccupy.domain.entity.Complaint;

public interface ComplaintRepository extends JpaRepository<Complaint, Long>, JpaSpecificationExecutor<Complaint> {

    @EntityGraph(attributePaths = {"photos"})
    @Query("select c from Complaint c where c.id = :id")
    Optional<Complaint> findDetailById(@Param("id") Long id);

    List<Complaint> findByApplicationIdOrderByCreatedAtDesc(Long applicationId);
}
