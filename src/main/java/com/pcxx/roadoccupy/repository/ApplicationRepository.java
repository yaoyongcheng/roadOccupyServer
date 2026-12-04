package com.pcxx.roadoccupy.repository;

import java.time.LocalDate;
import java.util.Collection;
import java.util.List;

import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.JpaSpecificationExecutor;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;

import com.pcxx.roadoccupy.domain.entity.Application;
import com.pcxx.roadoccupy.domain.enums.AppStatus;

/**
 * 申请单数据访问。
 *
 * <p>详情不在这里 join fetch 多个集合（Hibernate 不允许同时 fetch 多个 bag），
 * 由 hibernate.default_batch_fetch_size 在事务内批量加载，避免 N+1。</p>
 */
public interface ApplicationRepository
        extends JpaRepository<Application, Long>, JpaSpecificationExecutor<Application> {

    /** 冲突判定候选：同一天、待审批或已通过的单据。 */
    List<Application> findByApplyDateAndStatusIn(LocalDate applyDate, Collection<AppStatus> statuses);

    List<Application> findByApplyDateAndStatus(LocalDate applyDate, AppStatus status);

    List<Application> findByStatusAndApplyDateLessThanEqual(AppStatus status, LocalDate applyDate);

    long countByStatus(AppStatus status);

    long countByApplyDateAndStatus(LocalDate applyDate, AppStatus status);

    @Query("select max(a.code) from Application a where a.code like concat(:prefix, '%')")
    String findMaxCode(@Param("prefix") String prefix);
}
