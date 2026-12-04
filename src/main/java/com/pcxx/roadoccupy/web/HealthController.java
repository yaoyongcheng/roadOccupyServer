package com.pcxx.roadoccupy.web;

import java.time.LocalDateTime;
import java.util.LinkedHashMap;
import java.util.Map;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

import com.pcxx.roadoccupy.common.ApiResponse;

import io.swagger.v3.oas.annotations.Operation;
import io.swagger.v3.oas.annotations.tags.Tag;

/** 健康检查：/api/health 存活，/api/ready 就绪（含数据库连通性）。 */
@Tag(name = "健康检查")
@RestController
@RequestMapping("/api")
public class HealthController {

    private static final Logger log = LoggerFactory.getLogger(HealthController.class);

    private final JdbcTemplate jdbcTemplate;

    public HealthController(JdbcTemplate jdbcTemplate) {
        this.jdbcTemplate = jdbcTemplate;
    }

    @Operation(summary = "存活检查")
    @GetMapping("/health")
    public ApiResponse<Map<String, Object>> health() {
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("status", "UP");
        body.put("time", LocalDateTime.now());
        return ApiResponse.ok(body);
    }

    @Operation(summary = "就绪检查（数据库连通）")
    @GetMapping("/ready")
    public ApiResponse<Map<String, Object>> ready() {
        Map<String, Object> body = new LinkedHashMap<>();
        try {
            Integer one = jdbcTemplate.queryForObject("select 1", Integer.class);
            body.put("status", one != null && one == 1 ? "UP" : "DOWN");
            body.put("database", "UP");
        } catch (Exception e) {
            log.error("数据库就绪检查失败", e);
            body.put("status", "DOWN");
            body.put("database", "DOWN");
        }
        body.put("time", LocalDateTime.now());
        return ApiResponse.ok(body);
    }
}
