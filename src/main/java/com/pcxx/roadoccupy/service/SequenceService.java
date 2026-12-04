package com.pcxx.roadoccupy.service;

import java.time.LocalDate;
import java.time.format.DateTimeFormatter;
import java.util.Optional;

import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import com.pcxx.roadoccupy.domain.entity.BusinessSequence;
import com.pcxx.roadoccupy.repository.BusinessSequenceRepository;

/**
 * 单号生成：ZD-yyyyMMdd-001，按申请日期每日重置。
 *
 * <p>通过 business_sequence 行级锁串行化同一天的取号，保证并发下不重号。</p>
 */
@Service
public class SequenceService {

    private static final DateTimeFormatter COMPACT = DateTimeFormatter.ofPattern("yyyyMMdd");

    private final BusinessSequenceRepository sequenceRepository;

    public SequenceService(BusinessSequenceRepository sequenceRepository) {
        this.sequenceRepository = sequenceRepository;
    }

    @Transactional
    public String nextCode(LocalDate applyDate) {
        String prefix = "ZD-" + applyDate.format(COMPACT) + "-";
        Optional<BusinessSequence> locked = sequenceRepository.lockByBizDate(applyDate);
        BusinessSequence sequence;
        if (locked.isPresent()) {
            sequence = locked.get();
            sequence.setCurrentValue(sequence.getCurrentValue() + 1);
        } else {
            sequence = new BusinessSequence();
            sequence.setBizDate(applyDate);
            sequence.setPrefix(prefix);
            sequence.setCurrentValue(1);
        }
        sequenceRepository.saveAndFlush(sequence);
        return prefix + String.format("%03d", sequence.getCurrentValue());
    }
}
