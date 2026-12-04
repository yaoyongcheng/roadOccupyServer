package com.pcxx.roadoccupy.dto;

import lombok.Getter;
import lombok.Setter;

@Getter
@Setter
public class MeetingConfirmRequest {

    /** true 表示即使仍有冲突也强制确认（设计稿二次确认弹窗）。 */
    private boolean force;
}
