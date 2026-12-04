package com.pcxx.roadoccupy.service;

import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.List;

import javax.persistence.criteria.Predicate;

import org.springframework.data.domain.Page;
import org.springframework.data.domain.PageRequest;
import org.springframework.data.domain.Sort;
import org.springframework.data.jpa.domain.Specification;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.StringUtils;

import com.pcxx.roadoccupy.common.ApiException;
import com.pcxx.roadoccupy.common.ErrorCode;
import com.pcxx.roadoccupy.common.PageResult;
import com.pcxx.roadoccupy.config.AppProperties;
import com.pcxx.roadoccupy.domain.entity.Application;
import com.pcxx.roadoccupy.domain.entity.ApplicationHistory;
import com.pcxx.roadoccupy.domain.entity.Complaint;
import com.pcxx.roadoccupy.domain.entity.ComplaintPhoto;
import com.pcxx.roadoccupy.domain.enums.AppStatus;
import com.pcxx.roadoccupy.domain.enums.ComplaintStatus;
import com.pcxx.roadoccupy.dto.ComplaintCreateRequest;
import com.pcxx.roadoccupy.repository.ApplicationRepository;
import com.pcxx.roadoccupy.repository.ComplaintRepository;
import com.pcxx.roadoccupy.security.UserPrincipal;
import com.pcxx.roadoccupy.vo.ComplaintVO;

/** 现场投诉：劳务提交、列表、详情、管理员回复。 */
@Service
public class ComplaintService {

    private final ComplaintRepository complaintRepository;
    private final ApplicationRepository applicationRepository;
    private final ApplicationMapper applicationMapper;
    private final ComplaintMapper complaintMapper;
    private final AppProperties properties;

    public ComplaintService(ComplaintRepository complaintRepository, ApplicationRepository applicationRepository,
            ApplicationMapper applicationMapper, ComplaintMapper complaintMapper, AppProperties properties) {
        this.complaintRepository = complaintRepository;
        this.applicationRepository = applicationRepository;
        this.applicationMapper = applicationMapper;
        this.complaintMapper = complaintMapper;
        this.properties = properties;
    }

    @Transactional
    public ComplaintVO create(Long applicationId, ComplaintCreateRequest request, UserPrincipal user) {
        Application app = applicationRepository.findById(applicationId)
                .orElseThrow(() -> ApiException.notFound("申请单不存在"));
        if (!app.getOwnerId().equals(user.getId())) {
            throw ApiException.forbidden("只能对本人提交的申请进行投诉");
        }
        if (app.getStatus() == AppStatus.DRAFT) {
            throw ApiException.state("草稿状态的申请不能投诉");
        }
        List<String> photos = request.getPhotos() == null ? new ArrayList<>() : request.getPhotos();
        if (photos.size() > properties.getOccupy().getMaxPhotos()) {
            throw ApiException.invalid("最多 " + properties.getOccupy().getMaxPhotos() + " 张照片");
        }

        LocalDateTime now = LocalDateTime.now();
        Complaint complaint = new Complaint();
        complaint.setApplicationId(app.getId());
        complaint.setAppCode(app.getCode());
        complaint.setOwnerId(app.getOwnerId());
        complaint.setApplicantUnit(app.getApplicantUnit());
        complaint.setContact(app.getContact());
        complaint.setPhone(app.getPhone());
        List<com.pcxx.roadoccupy.vo.SegmentVO> segments = applicationMapper.segments(app);
        complaint.setRoadText(segments.isEmpty() ? "未选路段"
                : segments.stream()
                        .map(seg -> seg.getChainageText() + "（" + seg.getOccupyText() + "）")
                        .collect(java.util.stream.Collectors.joining("；")));
        complaint.setOccupyDate(app.getApplyDate());
        complaint.setStartTime(app.getStartTime());
        complaint.setEndTime(app.getEndTime());
        complaint.setReason(request.getReason().trim());
        complaint.setStatus(ComplaintStatus.SUBMITTED);
        complaint.setCreatedAt(now);

        int index = 0;
        for (String url : photos) {
            if (!StringUtils.hasText(url)) {
                continue;
            }
            ComplaintPhoto photo = new ComplaintPhoto();
            photo.setComplaint(complaint);
            photo.setPhotoUrl(url.trim());
            photo.setSortNo(index++);
            complaint.getPhotos().add(photo);
        }
        complaintRepository.save(complaint);

        ApplicationHistory history = new ApplicationHistory();
        history.setAction("提交现场投诉");
        history.setOperatorId(user.getId());
        history.setOperatorName(user.getName());
        history.setOccurredAt(now);
        app.addHistory(history);
        app.setUpdatedAt(now);
        applicationRepository.save(app);

        return complaintMapper.toVO(complaint);
    }

    @Transactional(readOnly = true)
    public PageResult<ComplaintVO> list(UserPrincipal user, ComplaintStatus status, int page, int size) {
        Specification<Complaint> spec = (root, query, cb) -> {
            List<Predicate> predicates = new ArrayList<>();
            if (!user.isManager()) {
                predicates.add(cb.equal(root.get("ownerId"), user.getId()));
            }
            if (status != null) {
                predicates.add(cb.equal(root.get("status"), status));
            }
            return cb.and(predicates.toArray(new Predicate[0]));
        };
        Page<Complaint> result = complaintRepository.findAll(spec, PageRequest.of(Math.max(page, 0),
                Math.min(Math.max(size, 1), 100), Sort.by(Sort.Direction.DESC, "createdAt")));
        List<ComplaintVO> items = new ArrayList<>();
        for (Complaint complaint : result.getContent()) {
            items.add(complaintMapper.toVO(complaint));
        }
        return PageResult.of(items, result.getNumber(), result.getSize(), result.getTotalElements());
    }

    @Transactional(readOnly = true)
    public ComplaintVO detail(Long id, UserPrincipal user) {
        Complaint complaint = complaintRepository.findDetailById(id)
                .orElseThrow(() -> ApiException.notFound("投诉单不存在"));
        if (!user.isManager() && !complaint.getOwnerId().equals(user.getId())) {
            throw ApiException.forbidden("无权查看他人的投诉");
        }
        return complaintMapper.toVO(complaint);
    }

    @Transactional
    public ComplaintVO reply(Long id, String opinion, UserPrincipal user) {
        Complaint complaint = complaintRepository.findDetailById(id)
                .orElseThrow(() -> ApiException.notFound("投诉单不存在"));
        if (complaint.getStatus() == ComplaintStatus.REPLIED) {
            throw new ApiException(ErrorCode.COMPLAINT_ALREADY_REPLIED);
        }
        LocalDateTime now = LocalDateTime.now();
        complaint.setStatus(ComplaintStatus.REPLIED);
        complaint.setReplyOperatorId(user.getId());
        complaint.setReplyOperator(user.getName());
        complaint.setReplyDept(user.getUnit());
        complaint.setReplyAt(now);
        complaint.setReplyOpinion(opinion.trim());
        complaintRepository.save(complaint);

        applicationRepository.findById(complaint.getApplicationId()).ifPresent(app -> {
            ApplicationHistory history = new ApplicationHistory();
            history.setAction("回复现场投诉");
            history.setOperatorId(user.getId());
            history.setOperatorName(user.getName());
            history.setOccurredAt(now);
            app.addHistory(history);
            app.setUpdatedAt(now);
            applicationRepository.save(app);
        });
        return complaintMapper.toVO(complaint);
    }
}
