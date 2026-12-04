package com.pcxx.roadoccupy.vo;

import com.fasterxml.jackson.annotation.JsonProperty;

import lombok.AllArgsConstructor;
import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/** 字段级变更明细。 */
@Getter
@Setter
@NoArgsConstructor
@AllArgsConstructor
public class HistoryChangeVO {

    private String field;

    @JsonProperty("from")
    private String from;

    @JsonProperty("to")
    private String to;
}
