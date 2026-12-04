package com.pcxx.roadoccupy.service;

import java.util.ArrayList;
import java.util.List;

import org.springframework.stereotype.Component;

import com.pcxx.roadoccupy.domain.entity.Complaint;
import com.pcxx.roadoccupy.domain.entity.ComplaintPhoto;
import com.pcxx.roadoccupy.domain.enums.ComplaintStatus;
import com.pcxx.roadoccupy.vo.ComplaintReplyVO;
import com.pcxx.roadoccupy.vo.ComplaintVO;

/** 投诉单装配。 */
@Component
public class ComplaintMapper {

    public ComplaintVO toVO(Complaint complaint) {
        List<String> photos = new ArrayList<>();
        for (ComplaintPhoto photo : complaint.getPhotos()) {
            photos.add(photo.getPhotoUrl());
        }
        ComplaintReplyVO reply = null;
        if (complaint.getStatus() == ComplaintStatus.REPLIED && complaint.getReplyAt() != null) {
            reply = ComplaintReplyVO.builder()
                    .operator(complaint.getReplyOperator())
                    .dept(complaint.getReplyDept())
                    .time(complaint.getReplyAt())
                    .opinion(complaint.getReplyOpinion())
                    .build();
        }
        return ComplaintVO.builder()
                .id(complaint.getId())
                .applicationId(complaint.getApplicationId())
                .appCode(complaint.getAppCode())
                .applicantUnit(complaint.getApplicantUnit())
                .contact(complaint.getContact())
                .phone(complaint.getPhone())
                .roadText(complaint.getRoadText())
                .date(complaint.getOccupyDate())
                .startTime(complaint.getStartTime())
                .endTime(complaint.getEndTime())
                .reason(complaint.getReason())
                .photos(photos)
                .status(complaint.getStatus())
                .statusLabel(complaint.getStatus().getLabel())
                .createdAt(complaint.getCreatedAt())
                .reply(reply)
                .build();
    }
}
