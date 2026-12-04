package com.pcxx.roadoccupy.config;

import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.format.DateTimeFormatter;
import java.util.HashMap;
import java.util.Map;

import org.springframework.boot.autoconfigure.flyway.FlywayConfigurationCustomizer;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

/**
 * 初始化 SQL 使用 ${today} / ${tomorrow} 等占位符，由启动日期动态替换，
 * 保证演示数据（昨日 / 今日 / 明日）始终相对当前日期，MySQL 与 H2 共用同一份脚本。
 */
@Configuration
public class DatabaseMigrationConfig {

    private static final DateTimeFormatter DATE_TIME = DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm:ss");
    private static final DateTimeFormatter COMPACT = DateTimeFormatter.ofPattern("yyyyMMdd");

    @Bean
    public FlywayConfigurationCustomizer flywayPlaceholders() {
        return configuration -> {
            LocalDate today = LocalDate.now();
            LocalDate tomorrow = today.plusDays(1);
            LocalDate yesterday = today.minusDays(1);
            LocalDateTime now = LocalDateTime.now().withNano(0).withSecond(0);

            Map<String, String> placeholders = new HashMap<>();
            placeholders.put("today", today.toString());
            placeholders.put("tomorrow", tomorrow.toString());
            placeholders.put("yesterday", yesterday.toString());
            placeholders.put("todayCompact", today.format(COMPACT));
            placeholders.put("tomorrowCompact", tomorrow.format(COMPACT));
            placeholders.put("yesterdayCompact", yesterday.format(COMPACT));
            placeholders.put("now", now.format(DATE_TIME));
            configuration.placeholders(placeholders);
        };
    }
}
