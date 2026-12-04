package com.pcxx.roadoccupy.web;

import java.util.ArrayList;
import java.util.List;

import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

import com.pcxx.roadoccupy.common.ApiResponse;
import com.pcxx.roadoccupy.config.AppProperties;
import com.pcxx.roadoccupy.domain.enums.AppStatus;
import com.pcxx.roadoccupy.domain.enums.ComplaintStatus;
import com.pcxx.roadoccupy.domain.enums.OccupyType;
import com.pcxx.roadoccupy.support.MetaData;
import com.pcxx.roadoccupy.vo.MetaVO;

import io.swagger.v3.oas.annotations.Operation;
import io.swagger.v3.oas.annotations.tags.Tag;

@Tag(name = "基础字典")
@RestController
@RequestMapping("/api/meta")
public class MetaController {

    private final AppProperties properties;

    public MetaController(AppProperties properties) {
        this.properties = properties;
    }

    @Operation(summary = "下拉选项与业务规则常量")
    @GetMapping
    public ApiResponse<MetaVO> meta() {
        List<MetaVO.EnumOption> occupyTypes = new ArrayList<>();
        for (OccupyType type : OccupyType.values()) {
            occupyTypes.add(new MetaVO.EnumOption(type.name(), type.getLabel()));
        }
        List<MetaVO.EnumOption> statuses = new ArrayList<>();
        for (AppStatus status : AppStatus.values()) {
            statuses.add(new MetaVO.EnumOption(status.name(), status.getLabel()));
        }
        List<MetaVO.EnumOption> complaintStatuses = new ArrayList<>();
        for (ComplaintStatus status : ComplaintStatus.values()) {
            complaintStatuses.add(new MetaVO.EnumOption(status.name(), status.getLabel()));
        }
        return ApiResponse.ok(MetaVO.builder()
                .purposes(new ArrayList<>(MetaData.PURPOSES))
                .vehicleTypes(new ArrayList<>(MetaData.VEHICLE_TYPES))
                .safetyMeasures(new ArrayList<>(MetaData.SAFETY_MEASURES))
                .rejectPresets(new ArrayList<>(MetaData.REJECT_PRESETS))
                .occupyTypes(occupyTypes)
                .statuses(statuses)
                .complaintStatuses(complaintStatuses)
                .maxSegments(properties.getOccupy().getMaxSegments())
                .maxSubmitSegments(properties.getOccupy().getMaxSubmitSegments())
                .minSegmentMeters(properties.getOccupy().getMinSegmentMeters())
                .maxPhotos(properties.getOccupy().getMaxPhotos())
                .conflictOverlapMinutes(properties.getOccupy().getConflictOverlapMinutes())
                .deadline(properties.getOccupy().getDeadline())
                .build());
    }
}
