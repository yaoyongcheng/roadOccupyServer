package com.pcxx.roadoccupy.repository;

import java.time.LocalDate;
import java.util.Optional;

import javax.persistence.LockModeType;

import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Lock;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;

import com.pcxx.roadoccupy.domain.entity.BusinessSequence;

public interface BusinessSequenceRepository extends JpaRepository<BusinessSequence, LocalDate> {

    /** 行级锁，保证并发下单号不重号。 */
    @Lock(LockModeType.PESSIMISTIC_WRITE)
    @Query("select s from BusinessSequence s where s.bizDate = :bizDate")
    Optional<BusinessSequence> lockByBizDate(@Param("bizDate") LocalDate bizDate);
}
