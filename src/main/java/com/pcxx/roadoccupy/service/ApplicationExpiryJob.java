package com.pcxx.roadoccupy.service;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;

/** 定时把已结束的占道置为「已完成」，保证状态与现场一致。 */
@Component
public class ApplicationExpiryJob {

    private static final Logger log = LoggerFactory.getLogger(ApplicationExpiryJob.class);

    private final ApplicationService applicationService;

    public ApplicationExpiryJob(ApplicationService applicationService) {
        this.applicationService = applicationService;
    }

    @Scheduled(fixedDelayString = "${app.occupy.expire-scan-millis:60000}",
            initialDelayString = "${app.occupy.expire-scan-initial-delay:15000}")
    public void expireFinished() {
        try {
            applicationService.expireFinished();
        } catch (Exception e) {
            log.error("占道到期扫描失败", e);
        }
    }
}
