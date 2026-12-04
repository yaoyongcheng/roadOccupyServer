package com.pcxx.roadoccupy.service;

import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.LocalTime;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.Comparator;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.stream.Collectors;

import javax.persistence.criteria.Join;
import javax.persistence.criteria.JoinType;
import javax.persistence.criteria.Predicate;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.data.domain.Page;
import org.springframework.data.domain.PageRequest;
import org.springframework.data.domain.Pageable;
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
import com.pcxx.roadoccupy.domain.entity.ApplicationSafety;
import com.pcxx.roadoccupy.domain.entity.ApplicationSegment;
import com.pcxx.roadoccupy.domain.entity.ApplicationVehicle;
import com.pcxx.roadoccupy.domain.entity.Complaint;
import com.pcxx.roadoccupy.domain.entity.Road;
import com.pcxx.roadoccupy.domain.enums.AppStatus;
import com.pcxx.roadoccupy.domain.enums.ApprovalAction;
import com.pcxx.roadoccupy.domain.enums.OccupySource;
import com.pcxx.roadoccupy.domain.enums.OccupyType;
import com.pcxx.roadoccupy.domain.enums.RangeMode;
import com.pcxx.roadoccupy.dto.ApplicationSaveRequest;
import com.pcxx.roadoccupy.dto.ManagerEditApproveRequest;
import com.pcxx.roadoccupy.dto.ResolveConflictRequest;
import com.pcxx.roadoccupy.dto.SegmentRequest;
import com.pcxx.roadoccupy.dto.VehicleRequest;
import com.pcxx.roadoccupy.repository.ApplicationRepository;
import com.pcxx.roadoccupy.repository.ComplaintRepository;
import com.pcxx.roadoccupy.security.UserPrincipal;
import com.pcxx.roadoccupy.support.FormatUtils;
import com.pcxx.roadoccupy.support.JsonCodec;
import com.pcxx.roadoccupy.support.MetaData;
import com.pcxx.roadoccupy.support.TimeUtils;
import com.pcxx.roadoccupy.vo.ApplicationDetailVO;
import com.pcxx.roadoccupy.vo.ApplicationSummaryVO;
import com.pcxx.roadoccupy.vo.ComplaintVO;
import com.pcxx.roadoccupy.vo.ConflictHitVO;
import com.pcxx.roadoccupy.vo.HistoryChangeVO;
import com.pcxx.roadoccupy.vo.SegmentVO;
import com.pcxx.roadoccupy.vo.VehicleVO;
import com.pcxx.roadoccupy.vo.WorkbenchSummaryVO;

/** 占道申请全生命周期：创建、草稿、提交、撤回、审批、修改、取消、到期。 */
@Service
public class ApplicationService {

    private static final Logger log = LoggerFactory.getLogger(ApplicationService.class);

    private final ApplicationRepository applicationRepository;
    private final ComplaintRepository complaintRepository;
    private final RoadCatalog roadCatalog;
    private final SequenceService sequenceService;
    private final ConflictService conflictService;
    private final ApplicationMapper applicationMapper;
    private final ComplaintMapper complaintMapper;
    private final JsonCodec jsonCodec;
    private final AppProperties properties;

    public ApplicationService(ApplicationRepository applicationRepository, ComplaintRepository complaintRepository,
            RoadCatalog roadCatalog, SequenceService sequenceService, ConflictService conflictService,
            ApplicationMapper applicationMapper, ComplaintMapper complaintMapper, JsonCodec jsonCodec,
            AppProperties properties) {
        this.applicationRepository = applicationRepository;
        this.complaintRepository = complaintRepository;
        this.roadCatalog = roadCatalog;
        this.sequenceService = sequenceService;
        this.conflictService = conflictService;
        this.applicationMapper = applicationMapper;
        this.complaintMapper = complaintMapper;
        this.jsonCodec = jsonCodec;
        this.properties = properties;
    }

    // ------------------------------------------------------------------ 查询

    @Transactional(readOnly = true)
    public PageResult<ApplicationSummaryVO> list(UserPrincipal user, List<AppStatus> statuses, String keyword,
            String occupyType, LocalDate date, String dateScope, int page, int size, String sort) {
        LocalDate effectiveDate = resolveDate(date, dateScope);
        Specification<Application> spec = buildSpec(user, statuses, keyword, occupyType, effectiveDate);
        Pageable pageable = PageRequest.of(Math.max(page, 0), Math.min(Math.max(size, 1), 100), resolveSort(sort));
        Page<Application> result = applicationRepository.findAll(spec, pageable);

        List<Application> content = new ArrayList<>(result.getContent());
        Map<LocalDate, List<Application>> pools = loadPools(content);
        List<ApplicationSummaryVO> items = new ArrayList<>();
        for (Application app : content) {
            List<ConflictHitVO> hits = user.isManager() && app.getStatus().isOpen()
                    ? conflictService.hits(app, pools.getOrDefault(app.getApplyDate(), Collections.emptyList()))
                    : Collections.emptyList();
            items.add(applicationMapper.toSummary(app, !hits.isEmpty(),
                    hits.isEmpty() ? null : hits.get(0).getSeverity()));
        }
        if (user.isManager() && statuses != null && statuses.size() == 1 && statuses.contains(AppStatus.PENDING)) {
            // 待审批列表：冲突单据优先，其次按开始时间
            items.sort(Comparator.comparing((ApplicationSummaryVO vo) -> vo.isConflict() ? 0 : 1)
                    .thenComparing(ApplicationSummaryVO::getStartTime));
        }
        return PageResult.of(items, result.getNumber(), result.getSize(), result.getTotalElements());
    }

    @Transactional(readOnly = true)
    public ApplicationDetailVO detail(Long id, UserPrincipal user) {
        Application app = requireDetail(id);
        if (!user.isManager() && !app.getOwnerId().equals(user.getId())) {
            throw ApiException.forbidden("无权查看他人的申请");
        }
        List<ComplaintVO> complaints = loadComplaints(app.getId());
        List<ConflictHitVO> hits = user.isManager() && app.getStatus().isOpen()
                ? conflictService.hits(app) : Collections.emptyList();
        return applicationMapper.toDetail(app, complaints, hits, user);
    }

    @Transactional(readOnly = true)
    public List<ConflictHitVO> conflicts(Long id, UserPrincipal user) {
        Application app = requireDetail(id);
        if (!user.isManager() && !app.getOwnerId().equals(user.getId())) {
            throw ApiException.forbidden("无权查看他人的申请");
        }
        if (!app.getStatus().isOpen()) {
            return Collections.emptyList();
        }
        return conflictService.hits(app);
    }

    @Transactional(readOnly = true)
    public WorkbenchSummaryVO workbenchSummary(UserPrincipal user) {
        long pending = applicationRepository.countByStatus(AppStatus.PENDING);
        LocalDate today = LocalDate.now();
        long approvedToday = applicationRepository.countByApplyDateAndStatus(today, AppStatus.APPROVED);
        long approvedTomorrow = applicationRepository.countByApplyDateAndStatus(today.plusDays(1), AppStatus.APPROVED);

        List<Application> pendingApps = applicationRepository.findAll(buildSpec(user,
                Collections.singletonList(AppStatus.PENDING), null, null, null));
        Map<LocalDate, List<Application>> pools = loadPools(pendingApps);
        long conflictCount = pendingApps.stream()
                .filter(app -> conflictService.isConflicting(app,
                        pools.getOrDefault(app.getApplyDate(), Collections.emptyList())))
                .count();
        return WorkbenchSummaryVO.builder()
                .pendingCount(pending)
                .conflictCount(conflictCount)
                .approvedToday(approvedToday)
                .approvedTomorrow(approvedTomorrow)
                .build();
    }

    // ------------------------------------------------------------------ 创建 / 修改

    @Transactional
    public ApplicationDetailVO create(ApplicationSaveRequest request, UserPrincipal user) {
        validate(request, user, true);
        LocalDateTime now = LocalDateTime.now();
        Application app = new Application();
        app.setCode(sequenceService.nextCode(request.getApplyDate()));
        app.setOwnerId(user.getId());
        app.setSource(OccupySource.LABOR);
        app.setStatus(request.isSubmit() ? AppStatus.PENDING : AppStatus.DRAFT);
        app.setCreatedAt(now);
        app.setUpdatedAt(now);
        applyFields(app, request, now);
        if (request.isSubmit()) {
            app.setSubmittedAt(now);
        }
        addHistory(app, request.isSubmit() ? "提交申请" : "保存草稿", user, null, now);
        applicationRepository.save(app);
        log.info("新建申请 code={} status={} ownerId={}", app.getCode(), app.getStatus(), user.getId());

        List<ConflictHitVO> hits = app.getStatus().isOpen() ? conflictService.hits(app) : Collections.emptyList();
        return applicationMapper.toDetail(app, Collections.emptyList(), hits, user);
    }

    @Transactional
    public ApplicationDetailVO update(Long id, ApplicationSaveRequest request, UserPrincipal user) {
        Application app = requireDetail(id);
        requireOwner(app, user);
        if (app.getStatus() != AppStatus.DRAFT && app.getStatus() != AppStatus.REJECTED) {
            throw ApiException.state("只有草稿或已驳回的申请可以修改");
        }
        validate(request, user, false);
        LocalDateTime now = LocalDateTime.now();
        AppStatus before = app.getStatus();
        List<HistoryChangeVO> changes = diff(app, request);

        applyFields(app, request, now);
        if (request.isSubmit()) {
            app.setStatus(AppStatus.PENDING);
            app.setSubmittedAt(now);
            clearApproval(app);
            addHistory(app, before == AppStatus.REJECTED ? "修改后重提" : "提交申请", user, changes, now);
        } else {
            app.setStatus(AppStatus.DRAFT);
            addHistory(app, "保存草稿", user, null, now);
        }
        applicationRepository.save(app);

        List<ConflictHitVO> hits = app.getStatus().isOpen() ? conflictService.hits(app) : Collections.emptyList();
        return applicationMapper.toDetail(app, loadComplaints(app.getId()), hits, user);
    }

    @Transactional
    public ApplicationDetailVO submit(Long id, UserPrincipal user) {
        Application app = requireDetail(id);
        requireOwner(app, user);
        if (app.getStatus() != AppStatus.DRAFT && app.getStatus() != AppStatus.REJECTED) {
            throw ApiException.state("当前状态不能提交");
        }
        validateEntityForSubmit(app);
        LocalDateTime now = LocalDateTime.now();
        boolean resubmit = app.getStatus() == AppStatus.REJECTED;
        app.setStatus(AppStatus.PENDING);
        app.setSubmittedAt(now);
        app.setUpdatedAt(now);
        clearApproval(app);
        addHistory(app, resubmit ? "修改后重提" : "提交申请", user, null, now);
        applicationRepository.save(app);

        List<ConflictHitVO> hits = conflictService.hits(app);
        return applicationMapper.toDetail(app, loadComplaints(app.getId()), hits, user);
    }

    @Transactional
    public ApplicationDetailVO withdraw(Long id, UserPrincipal user) {
        Application app = requireDetail(id);
        requireOwner(app, user);
        if (app.getStatus() != AppStatus.PENDING) {
            throw ApiException.state("只有待审批的申请可以撤回");
        }
        LocalDateTime now = LocalDateTime.now();
        app.setStatus(AppStatus.DRAFT);
        app.setUpdatedAt(now);
        clearApproval(app);
        addHistory(app, "撤回申请", user, null, now);
        applicationRepository.save(app);
        return applicationMapper.toDetail(app, loadComplaints(app.getId()), Collections.emptyList(), user);
    }

    // ------------------------------------------------------------------ 审批

    @Transactional
    public ApplicationDetailVO approve(Long id, String opinion, UserPrincipal user) {
        Application app = requireDetail(id);
        requirePending(app);
        LocalDateTime now = LocalDateTime.now();
        app.setStatus(AppStatus.APPROVED);
        app.setUpdatedAt(now);
        fillApproval(app, user, now, ApprovalAction.APPROVE,
                StringUtils.hasText(opinion) ? opinion.trim() : "同意", null);
        addHistory(app, "审批通过", user, null, now);
        applicationRepository.save(app);
        log.info("审批通过 code={} approver={}", app.getCode(), user.getName());
        return applicationMapper.toDetail(app, loadComplaints(app.getId()), Collections.emptyList(), user);
    }

    @Transactional
    public ApplicationDetailVO reject(Long id, String opinion, UserPrincipal user) {
        Application app = requireDetail(id);
        requirePending(app);
        if (!StringUtils.hasText(opinion)) {
            throw ApiException.invalid("驳回必须填写意见");
        }
        LocalDateTime now = LocalDateTime.now();
        app.setStatus(AppStatus.REJECTED);
        app.setUpdatedAt(now);
        fillApproval(app, user, now, ApprovalAction.REJECT, opinion.trim(), null);
        addHistory(app, "驳回", user, null, now);
        applicationRepository.save(app);
        return applicationMapper.toDetail(app, loadComplaints(app.getId()), Collections.emptyList(), user);
    }

    @Transactional
    public ApplicationDetailVO approveWithEdit(Long id, ManagerEditApproveRequest request, UserPrincipal user) {
        Application app = requireDetail(id);
        requirePending(app);
        validate(request, user, false);
        LocalDateTime now = LocalDateTime.now();
        List<HistoryChangeVO> changes = diff(app, request);
        applyFields(app, request, now);
        app.setStatus(AppStatus.APPROVED);
        fillApproval(app, user, now, ApprovalAction.APPROVE_AFTER_EDIT, request.getAdjustNote().trim(),
                request.getAdjustNote().trim());
        addHistory(app, "修改后通过", user, changes, now);
        applicationRepository.save(app);
        return applicationMapper.toDetail(app, loadComplaints(app.getId()), Collections.emptyList(), user);
    }

    @Transactional
    public ApplicationDetailVO managerEdit(Long id, ApplicationSaveRequest request, UserPrincipal user) {
        Application app = requireDetail(id);
        if (app.getStatus() != AppStatus.PENDING && app.getStatus() != AppStatus.APPROVED) {
            throw ApiException.state("只有待审批或已通过的申请可以编辑");
        }
        validate(request, user, false);
        LocalDateTime now = LocalDateTime.now();
        List<HistoryChangeVO> changes = diff(app, request);
        applyFields(app, request, now);
        addHistory(app, "修改单据", user, changes, now);
        applicationRepository.save(app);
        List<ConflictHitVO> hits = app.getStatus().isOpen() ? conflictService.hits(app) : Collections.emptyList();
        return applicationMapper.toDetail(app, loadComplaints(app.getId()), hits, user);
    }

    @Transactional
    public ApplicationDetailVO cancel(Long id, UserPrincipal user) {
        Application app = requireDetail(id);
        if (!app.getStatus().isOpen()) {
            throw ApiException.state("只有待审批或已通过的占道可以取消");
        }
        LocalDateTime now = LocalDateTime.now();
        app.setStatus(AppStatus.REJECTED);
        app.setUpdatedAt(now);
        fillApproval(app, user, now, ApprovalAction.CANCEL, "管理员取消占道", null);
        addHistory(app, "取消占道", user, null, now);
        applicationRepository.save(app);
        log.info("取消占道 code={} operator={}", app.getCode(), user.getName());
        return applicationMapper.toDetail(app, loadComplaints(app.getId()), Collections.emptyList(), user);
    }

    /** 管理员在地图上现场补录：直接生成已通过单据。 */
    @Transactional
    public ApplicationDetailVO createByManager(ApplicationSaveRequest request, UserPrincipal user) {
        validate(request, user, true);
        LocalDateTime now = LocalDateTime.now();
        Application app = new Application();
        app.setCode(sequenceService.nextCode(request.getApplyDate()));
        app.setOwnerId(user.getId());
        app.setSource(OccupySource.MANAGER);
        app.setStatus(AppStatus.APPROVED);
        app.setSubmittedAt(now);
        app.setCreatedAt(now);
        app.setUpdatedAt(now);
        applyFields(app, request, now);
        fillApproval(app, user, now, ApprovalAction.APPROVE, "管理员现场补录", null);
        addHistory(app, "管理员补录", user, null, now);
        applicationRepository.save(app);
        log.info("管理员补录 code={} operator={}", app.getCode(), user.getName());
        return applicationMapper.toDetail(app, Collections.emptyList(),
                conflictService.hits(app), user);
    }

    // ------------------------------------------------------------------ 协调会

    @Transactional
    public int resolveKeepFirst(ResolveConflictRequest request, UserPrincipal user) {
        List<Application> apps = new ArrayList<>(applicationRepository.findAllById(request.getApplicationIds()));
        apps.removeIf(app -> !app.getStatus().isOpen());
        if (apps.isEmpty()) {
            throw ApiException.notFound("没有可处理的申请");
        }
        apps.sort(Comparator.comparing(Application::getSubmittedAt,
                Comparator.nullsLast(Comparator.<LocalDateTime>naturalOrder()))
                .thenComparing(Application::getCreatedAt,
                        Comparator.nullsLast(Comparator.<LocalDateTime>naturalOrder())));
        LocalDateTime now = LocalDateTime.now();
        for (int i = 0; i < apps.size(); i++) {
            Application app = apps.get(i);
            if (i == 0) {
                if (app.getStatus() == AppStatus.PENDING) {
                    app.setStatus(AppStatus.APPROVED);
                    fillApproval(app, user, now, ApprovalAction.APPROVE, "协调会保留原单", null);
                    addHistory(app, "协调会通过原单", user, null, now);
                }
            } else if (app.getStatus().isOpen()) {
                app.setStatus(AppStatus.REJECTED);
                fillApproval(app, user, now, ApprovalAction.REJECT, "协调会决定：路段已被占用", null);
                addHistory(app, "协调会驳回", user, null, now);
            }
            app.setUpdatedAt(now);
            applicationRepository.save(app);
        }
        return apps.size();
    }

    // ------------------------------------------------------------------ 定时任务

    /** 已通过且占道时段结束的单据置为已完成（幂等）。 */
    @Transactional
    public int expireFinished() {
        LocalDate today = LocalDate.now();
        List<Application> candidates =
                applicationRepository.findByStatusAndApplyDateLessThanEqual(AppStatus.APPROVED, today);
        int expired = 0;
        LocalDateTime now = LocalDateTime.now();
        for (Application app : candidates) {
            LocalDateTime end = TimeUtils.endDateTime(app.getApplyDate(), app.getEndTime());
            if (now.isBefore(end)) {
                continue;
            }
            app.setStatus(AppStatus.EXPIRED);
            app.setUpdatedAt(now);
            ApplicationHistory history = new ApplicationHistory();
            history.setAction("占道结束，已完成");
            history.setOperatorName("系统");
            history.setOccurredAt(now);
            app.addHistory(history);
            applicationRepository.save(app);
            expired++;
        }
        if (expired > 0) {
            log.info("占道到期自动完成 {} 张", expired);
        }
        return expired;
    }

    // ------------------------------------------------------------------ 内部方法

    private Application requireDetail(Long id) {
        return applicationRepository.findById(id)
                .orElseThrow(() -> ApiException.notFound("申请单不存在"));
    }

    private void requireOwner(Application app, UserPrincipal user) {
        if (!app.getOwnerId().equals(user.getId())) {
            throw ApiException.forbidden("只能操作本人的申请");
        }
    }

    private void requirePending(Application app) {
        if (app.getStatus() != AppStatus.PENDING) {
            throw ApiException.state("只有待审批的申请可以审批");
        }
    }

    private void clearApproval(Application app) {
        app.setApproverId(null);
        app.setApproverName(null);
        app.setApproverDept(null);
        app.setApprovedAt(null);
        app.setApprovalOpinion(null);
        app.setApprovalAction(null);
        app.setAdjustNote(null);
    }

    private void fillApproval(Application app, UserPrincipal user, LocalDateTime now, ApprovalAction action,
            String opinion, String adjustNote) {
        app.setApproverId(user.getId());
        app.setApproverName(user.getName());
        app.setApproverDept(user.getUnit());
        app.setApprovedAt(now);
        app.setApprovalAction(action);
        app.setApprovalOpinion(opinion);
        app.setAdjustNote(adjustNote);
    }

    private void addHistory(Application app, String action, UserPrincipal user, List<HistoryChangeVO> changes,
            LocalDateTime now) {
        ApplicationHistory history = new ApplicationHistory();
        history.setAction(action);
        history.setOperatorId(user.getId());
        history.setOperatorName(user.getName());
        history.setOccurredAt(now);
        if (changes != null && !changes.isEmpty()) {
            history.setChangesJson(jsonCodec.write(changes));
        }
        app.addHistory(history);
    }

    /** 校验并写入表单字段（同时重建路段、车辆、安全措施明细）。 */
    private void applyFields(Application app, ApplicationSaveRequest request, LocalDateTime now) {
        OccupyType defaultOccupy = parseOccupyType(request.getDefaultOccupy());
        app.setApplicantUnit(request.getApplicantUnit().trim());
        app.setUnitShort(FormatUtils.guessShort(request.getApplicantUnit().trim()));
        app.setContact(request.getContact().trim());
        app.setPhone(request.getPhone().trim());
        app.setReason(request.getReason().trim());
        app.setPurpose(request.getPurpose());
        app.setApplyDate(request.getApplyDate());
        app.setStartTime(request.getStartTime());
        app.setEndTime(request.getEndTime());
        app.setDefaultOccupy(defaultOccupy);
        app.setRemark(request.getRemark() == null ? "" : request.getRemark().trim());
        app.setUpdatedAt(now);

        app.clearSegments();
        int index = 0;
        for (SegmentRequest segmentRequest : request.getSegments()) {
            Road road = roadCatalog.get(segmentRequest.getFeatureId());
            RangeMode rangeMode = parseRangeMode(segmentRequest.getRangeMode());
            int start = segmentRequest.getStartM();
            int end = segmentRequest.getEndM();
            if (rangeMode == RangeMode.ALL) {
                start = 0;
                end = road.getLengthM() == null ? end : road.getLengthM().intValue();
            }
            ApplicationSegment segment = new ApplicationSegment();
            segment.setApplication(app);
            segment.setFeatureId(road.getFeatureId());
            segment.setRangeMode(rangeMode);
            segment.setStartM(start);
            segment.setEndM(end);
            segment.setOccupyType(parseOccupyType(segmentRequest.getOccupyType()));
            segment.setSortNo(index++);
            app.getSegments().add(segment);
        }

        app.clearVehicles();
        index = 0;
        List<VehicleRequest> vehicles = request.getVehicles() == null
                ? Collections.<VehicleRequest>emptyList() : request.getVehicles();
        for (VehicleRequest vehicleRequest : vehicles) {
            if (!StringUtils.hasText(vehicleRequest.getType())) {
                continue;
            }
            ApplicationVehicle vehicle = new ApplicationVehicle();
            vehicle.setApplication(app);
            vehicle.setVehicleType(vehicleRequest.getType().trim());
            vehicle.setQuantity(Math.max(1, vehicleRequest.getCount()));
            vehicle.setNote(vehicleRequest.getNote() == null ? null : vehicleRequest.getNote().trim());
            vehicle.setSortNo(index++);
            app.getVehicles().add(vehicle);
        }

        app.clearSafety();
        index = 0;
        Set<String> seen = new HashSet<>();
        List<String> safetyMeasures = request.getSafety() == null
                ? Collections.<String>emptyList() : request.getSafety();
        for (String measure : safetyMeasures) {
            if (!StringUtils.hasText(measure) || !seen.add(measure.trim())) {
                continue;
            }
            ApplicationSafety safety = new ApplicationSafety();
            safety.setApplication(app);
            safety.setMeasure(measure.trim());
            safety.setSortNo(index++);
            app.getSafety().add(safety);
        }
    }

    /** 保存 / 提交前的统一校验。 */
    private void validate(ApplicationSaveRequest request, UserPrincipal user, boolean creating) {
        if (!MetaData.isValidPurpose(request.getPurpose())) {
            throw ApiException.invalid("用途不在可选范围内");
        }
        parseOccupyType(request.getDefaultOccupy());
        if (TimeUtils.toMinutes(request.getEndTime()) <= TimeUtils.toMinutes(request.getStartTime())) {
            throw ApiException.invalid("结束时间必须晚于开始时间");
        }
        if (request.getApplyDate().isBefore(LocalDate.now())) {
            throw ApiException.invalid("申请日期不能早于今天");
        }
        int maxSegments = properties.getOccupy().getMaxSegments();
        if (request.getSegments().size() > maxSegments) {
            throw ApiException.invalid("一条申请最多 " + maxSegments + " 段");
        }
        for (SegmentRequest segmentRequest : request.getSegments()) {
            validateSegment(segmentRequest);
        }
        for (VehicleRequest vehicleRequest : request.getVehicles() == null
                ? Collections.<VehicleRequest>emptyList() : request.getVehicles()) {
            if (StringUtils.hasText(vehicleRequest.getType())
                    && !MetaData.isValidVehicleType(vehicleRequest.getType().trim())) {
                throw ApiException.invalid("车辆类型不在可选范围内：" + vehicleRequest.getType());
            }
        }
        for (String measure : request.getSafety() == null
                ? Collections.<String>emptyList() : request.getSafety()) {
            if (StringUtils.hasText(measure) && !MetaData.isValidMeasure(measure.trim())) {
                throw ApiException.invalid("安全措施不在可选范围内：" + measure);
            }
        }
        boolean hasSafety = request.getSafety() != null
                && request.getSafety().stream().anyMatch(StringUtils::hasText);
        if (request.isSubmit() && !hasSafety) {
            throw ApiException.invalid("请选择安全措施");
        }
        if (user.isManager()) {
            return;
        }
        // 劳务端规则：只能申请次日；提交时一次只能选一段；15:30 后不再受理新的次日申请
        LocalDate expected = LocalDate.now().plusDays(properties.getOccupy().getApplyDaysAhead());
        if (!expected.equals(request.getApplyDate())) {
            throw ApiException.invalid("劳务端仅可申请次日（" + expected + "）的占道");
        }
        if (request.isSubmit()) {
            if (request.getSegments().size() > properties.getOccupy().getMaxSubmitSegments()) {
                throw ApiException.invalid("一次只能选择一段路");
            }
            if (creating && !LocalTime.now().isBefore(properties.getOccupy().deadlineTime())) {
                throw new ApiException(ErrorCode.OCCUPY_DEADLINE_PASSED);
            }
        }
    }

    private void validateSegment(SegmentRequest request) {
        Road road = roadCatalog.get(request.getFeatureId());
        OccupyType type = parseOccupyType(request.getOccupyType());
        int start = request.getStartM();
        int end = request.getEndM();
        if (end <= start) {
            throw ApiException.invalid("占道结束里程必须大于起始里程");
        }
        if (end - start < properties.getOccupy().getMinSegmentMeters()) {
            throw ApiException.invalid("占道范围至少 " + properties.getOccupy().getMinSegmentMeters() + " 米");
        }
        double length = road.getLengthM() == null ? 0 : road.getLengthM().doubleValue();
        if (start < 0 || end > length) {
            throw ApiException.invalid("占道范围超出 " + road.getName() + " 的里程（0–" + (int) length + "m）");
        }
        if (!road.isAllowHalf() && type == OccupyType.HALF) {
            throw ApiException.invalid(road.getName() + " 不允许半占，只能全占");
        }
    }

    /** 提交时对已保存数据做二次校验，防止草稿缺项。 */
    private void validateEntityForSubmit(Application app) {
        if (app.getSegments().isEmpty()) {
            throw ApiException.invalid("请至少选择一段道路");
        }
        if (app.getSafety().isEmpty()) {
            throw ApiException.invalid("请选择安全措施");
        }
        if (TimeUtils.toMinutes(app.getEndTime()) <= TimeUtils.toMinutes(app.getStartTime())) {
            throw ApiException.invalid("结束时间必须晚于开始时间");
        }
        if (app.getSegments().size() > properties.getOccupy().getMaxSubmitSegments()) {
            throw ApiException.invalid("一次只能选择一段路");
        }
        for (ApplicationSegment segment : app.getSegments()) {
            Road road = roadCatalog.get(segment.getFeatureId());
            if (segment.getEndM() - segment.getStartM() < properties.getOccupy().getMinSegmentMeters()) {
                throw ApiException.invalid("占道范围至少 " + properties.getOccupy().getMinSegmentMeters() + " 米");
            }
            if (!road.isAllowHalf() && segment.getOccupyType() == OccupyType.HALF) {
                throw ApiException.invalid(road.getName() + " 不允许半占，只能全占");
            }
        }
    }

    private List<HistoryChangeVO> diff(Application app, ApplicationSaveRequest request) {
        List<HistoryChangeVO> changes = new ArrayList<>();
        addChange(changes, "申请单位", app.getApplicantUnit(), request.getApplicantUnit().trim());
        addChange(changes, "占道类型", FormatUtils.occupyText(app.getDefaultOccupy()),
                FormatUtils.occupyText(parseOccupyType(request.getDefaultOccupy())));
        addChange(changes, "联系人", app.getContact(), request.getContact().trim());
        addChange(changes, "联系电话", app.getPhone(), request.getPhone().trim());
        addChange(changes, "作业内容", app.getReason(), request.getReason().trim());
        addChange(changes, "用途", app.getPurpose(), request.getPurpose());
        addChange(changes, "时段", app.getStartTime() + "–" + app.getEndTime(),
                request.getStartTime() + "–" + request.getEndTime());
        addChange(changes, "占道位置", storedSegmentText(app.getSegments()), requestSegmentText(request.getSegments()));
        addChange(changes, "车辆设备", storedVehicleText(app.getVehicles()), requestVehicleText(request.getVehicles()));
        addChange(changes, "安全措施", storedSafetyText(app.getSafety()),
                request.getSafety() == null ? "无" : String.join("、", request.getSafety()));
        addChange(changes, "备注", emptyAsNone(app.getRemark()), emptyAsNone(request.getRemark()));
        return changes;
    }

    private void addChange(List<HistoryChangeVO> changes, String field, String before, String after) {
        String from = before == null ? "" : before;
        String to = after == null ? "" : after;
        if (!from.equals(to)) {
            changes.add(new HistoryChangeVO(field, from, to));
        }
    }

    private String storedSegmentText(List<ApplicationSegment> segments) {
        if (segments.isEmpty()) {
            return "未选路段";
        }
        return segments.stream()
                .map(seg -> FormatUtils.segmentText(roadCatalog.find(seg.getFeatureId()), seg.getStartM(),
                        seg.getEndM()))
                .collect(Collectors.joining("；"));
    }

    private String requestSegmentText(List<SegmentRequest> segments) {
        if (segments == null || segments.isEmpty()) {
            return "未选路段";
        }
        return segments.stream()
                .map(seg -> FormatUtils.segmentText(roadCatalog.get(seg.getFeatureId()), seg.getStartM(),
                        seg.getEndM()))
                .collect(Collectors.joining("；"));
    }

    private String storedVehicleText(List<ApplicationVehicle> vehicles) {
        if (vehicles.isEmpty()) {
            return "未填";
        }
        return vehicles.stream().map(vehicle -> {
            String name = "其他".equals(vehicle.getVehicleType()) && StringUtils.hasText(vehicle.getNote())
                    ? vehicle.getNote() : vehicle.getVehicleType();
            return name + "×" + vehicle.getQuantity();
        }).collect(Collectors.joining("、"));
    }

    private String requestVehicleText(List<VehicleRequest> vehicles) {
        if (vehicles == null || vehicles.isEmpty()) {
            return "未填";
        }
        String text = vehicles.stream()
                .filter(vehicle -> StringUtils.hasText(vehicle.getType()))
                .map(vehicle -> ("其他".equals(vehicle.getType()) && StringUtils.hasText(vehicle.getNote())
                        ? vehicle.getNote() : vehicle.getType()) + "×" + Math.max(1, vehicle.getCount()))
                .collect(Collectors.joining("、"));
        return text.isEmpty() ? "未填" : text;
    }

    private String storedSafetyText(List<ApplicationSafety> safety) {
        return safety.isEmpty() ? "无"
                : safety.stream().map(ApplicationSafety::getMeasure).collect(Collectors.joining("、"));
    }

    private String emptyAsNone(String value) {
        return value == null || value.trim().isEmpty() ? "无" : value;
    }

    private OccupyType parseOccupyType(String value) {
        if (!StringUtils.hasText(value)) {
            throw ApiException.invalid("占道类型只能是 FULL 或 HALF");
        }
        try {
            return OccupyType.valueOf(value.trim().toUpperCase());
        } catch (RuntimeException e) {
            throw ApiException.invalid("占道类型只能是 FULL 或 HALF");
        }
    }

    private RangeMode parseRangeMode(String value) {
        if (!StringUtils.hasText(value)) {
            return RangeMode.CUSTOM;
        }
        try {
            return RangeMode.valueOf(value.trim().toUpperCase());
        } catch (RuntimeException e) {
            return RangeMode.CUSTOM;
        }
    }

    private LocalDate resolveDate(LocalDate date, String dateScope) {
        if (date != null) {
            return date;
        }
        if (!StringUtils.hasText(dateScope) || "ALL".equalsIgnoreCase(dateScope)) {
            return null;
        }
        if ("TODAY".equalsIgnoreCase(dateScope)) {
            return LocalDate.now();
        }
        if ("TOMORROW".equalsIgnoreCase(dateScope)) {
            return LocalDate.now().plusDays(1);
        }
        if ("YESTERDAY".equalsIgnoreCase(dateScope)) {
            return LocalDate.now().minusDays(1);
        }
        throw ApiException.invalid("dateScope 只能是 TODAY / TOMORROW / YESTERDAY / ALL");
    }

    private Sort resolveSort(String sort) {
        if ("SUBMIT_ASC".equalsIgnoreCase(sort)) {
            return Sort.by(Sort.Direction.ASC, "submittedAt");
        }
        if ("APPLY_DATE_ASC".equalsIgnoreCase(sort)) {
            return Sort.by(Sort.Direction.ASC, "applyDate").and(Sort.by(Sort.Direction.ASC, "startTime"));
        }
        return Sort.by(Sort.Direction.DESC, "updatedAt");
    }

    private Specification<Application> buildSpec(UserPrincipal user, List<AppStatus> statuses, String keyword,
            String occupyType, LocalDate date) {
        return (root, query, cb) -> {
            List<Predicate> predicates = new ArrayList<>();
            if (!user.isManager()) {
                predicates.add(cb.equal(root.get("ownerId"), user.getId()));
            }
            if (statuses != null && !statuses.isEmpty()) {
                predicates.add(root.get("status").in(statuses));
            }
            if (date != null) {
                predicates.add(cb.equal(root.get("applyDate"), date));
            }

            Join<Application, ApplicationSegment> segmentJoin = null;
            if (StringUtils.hasText(occupyType)) {
                OccupyType type = parseOccupyType(occupyType);
                segmentJoin = root.join("segments", JoinType.LEFT);
                query.distinct(true);
                predicates.add(cb.or(cb.equal(segmentJoin.get("occupyType"), type),
                        cb.equal(root.get("defaultOccupy"), type)));
            }

            if (StringUtils.hasText(keyword)) {
                String like = "%" + keyword.trim().toLowerCase() + "%";
                List<Predicate> ors = new ArrayList<>(Arrays.asList(
                        cb.like(cb.lower(root.<String>get("code")), like),
                        cb.like(cb.lower(root.<String>get("reason")), like),
                        cb.like(cb.lower(root.<String>get("purpose")), like),
                        cb.like(cb.lower(root.<String>get("applicantUnit")), like),
                        cb.like(cb.lower(root.<String>get("contact")), like),
                        cb.like(cb.lower(root.<String>get("phone")), like)));
                List<String> roadIds = roadCatalog.idsByName(keyword);
                if (!roadIds.isEmpty()) {
                    Join<Application, ApplicationSegment> roadJoin =
                            segmentJoin != null ? segmentJoin : root.join("segments", JoinType.LEFT);
                    query.distinct(true);
                    ors.add(roadJoin.get("featureId").in(roadIds));
                }
                predicates.add(cb.or(ors.toArray(new Predicate[0])));
            }
            return cb.and(predicates.toArray(new Predicate[0]));
        };
    }

    private Map<LocalDate, List<Application>> loadPools(List<Application> apps) {
        Map<LocalDate, List<Application>> pools = new java.util.HashMap<>();
        for (Application app : apps) {
            LocalDate date = app.getApplyDate();
            if (date != null && !pools.containsKey(date)) {
                pools.put(date, conflictService.pool(date));
            }
        }
        return pools;
    }

    private List<ComplaintVO> loadComplaints(Long applicationId) {
        List<Complaint> complaints = complaintRepository.findByApplicationIdOrderByCreatedAtDesc(applicationId);
        List<ComplaintVO> list = new ArrayList<>();
        for (Complaint complaint : complaints) {
            list.add(complaintMapper.toVO(complaint));
        }
        return list;
    }

    /** 供投诉服务复用的路段文本（含占道类型）。 */
    public String roadTextOf(Application app) {
        List<SegmentVO> segments = applicationMapper.segments(app);
        if (segments.isEmpty()) {
            return "未选路段";
        }
        return segments.stream()
                .map(seg -> seg.getChainageText() + "（" + seg.getOccupyText() + "）")
                .collect(Collectors.joining("；"));
    }

    public Application requireById(Long id) {
        return requireDetail(id);
    }
}
