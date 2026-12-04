package com.pcxx.roadoccupy.support;

import java.io.IOException;
import java.util.Collections;
import java.util.List;

import org.springframework.stereotype.Component;

import com.fasterxml.jackson.core.JsonProcessingException;
import com.fasterxml.jackson.core.type.TypeReference;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.pcxx.roadoccupy.vo.HistoryChangeVO;

/** JSON 读写封装（处理记录变更明细、折线坐标）。 */
@Component
public class JsonCodec {

    private static final TypeReference<List<HistoryChangeVO>> CHANGES_TYPE =
            new TypeReference<List<HistoryChangeVO>>() {
            };

    private final ObjectMapper objectMapper;

    public JsonCodec(ObjectMapper objectMapper) {
        this.objectMapper = objectMapper;
    }

    public String write(Object value) {
        try {
            return objectMapper.writeValueAsString(value);
        } catch (JsonProcessingException e) {
            throw new IllegalStateException("序列化失败", e);
        }
    }

    public List<HistoryChangeVO> readChanges(String json) {
        if (json == null || json.trim().isEmpty()) {
            return Collections.emptyList();
        }
        try {
            return objectMapper.readValue(json, CHANGES_TYPE);
        } catch (IOException e) {
            return Collections.emptyList();
        }
    }

    public Object readRaw(String json) {
        if (json == null || json.trim().isEmpty()) {
            return Collections.emptyList();
        }
        try {
            return objectMapper.readValue(json, Object.class);
        } catch (IOException e) {
            return Collections.emptyList();
        }
    }
}
