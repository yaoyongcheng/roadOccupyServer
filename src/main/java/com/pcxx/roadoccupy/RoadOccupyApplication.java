package com.pcxx.roadoccupy;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.boot.autoconfigure.security.servlet.UserDetailsServiceAutoConfiguration;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.scheduling.annotation.EnableScheduling;

import com.pcxx.roadoccupy.config.AppProperties;

/**
 * 水平交通临时占道综合管理系统 - 后端入口。
 *
 * <p>仅提供 HTTP API，前端（设计稿）通过 Axios/Fetch 调用。</p>
 */
@SpringBootApplication(exclude = UserDetailsServiceAutoConfiguration.class)
@EnableScheduling
@EnableConfigurationProperties(AppProperties.class)
public class RoadOccupyApplication {

    public static void main(String[] args) {
        SpringApplication.run(RoadOccupyApplication.class, args);
    }
}
