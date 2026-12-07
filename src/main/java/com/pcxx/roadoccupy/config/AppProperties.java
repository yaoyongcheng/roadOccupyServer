package com.pcxx.roadoccupy.config;

import java.time.LocalTime;
import java.util.ArrayList;
import java.util.List;

import org.springframework.boot.context.properties.ConfigurationProperties;

import lombok.Getter;
import lombok.Setter;

/** 应用配置项（全部来自环境变量或 application.yml，启动时集中可见）。 */
@Getter
@Setter
@ConfigurationProperties(prefix = "app")
public class AppProperties {

    private Jwt jwt = new Jwt();
    private Occupy occupy = new Occupy();
    private Cors cors = new Cors();
    private Integration integration = new Integration();

    @Getter
    @Setter
    public static class Jwt {
        /** HS256 密钥，长度至少 32 字节。生产通过环境变量 JWT_SECRET 注入。 */
        private String secret = "pcxx-road-occupy-dev-secret-key-please-change-in-production";
        /** 访问令牌有效期（天），默认 30 天（1 个月）。 */
        private int accessTokenDays = 30;
        /** 刷新令牌有效期（天），与访问令牌同步过期。 */
        private int refreshTokenDays = 30;
        private String issuer = "road-occupy";
    }

    @Getter
    @Setter
    public static class Occupy {
        /** 次日申请截止时间（HH:mm），超过后不再接受新的次日申请。 */
        private String deadline = "15:30";
        /** 劳务端只能申请次日的占道。 */
        private int applyDaysAhead = 1;
        /** 一张单最多可选路段数（提交时校验）。 */
        private int maxSegments = 3;
        /** 提交时允许的路段数（设计稿：一次只能选择一段路）。 */
        private int maxSubmitSegments = 1;
        /** 单段占道最小长度（米）。 */
        private int minSegmentMeters = 10;
        /** 判定冲突的最小时间重叠（分钟）。 */
        private int conflictOverlapMinutes = 30;
        /** 投诉最多照片数。 */
        private int maxPhotos = 3;
        /** 占道到期扫描间隔（毫秒）。 */
        private long expireScanMillis = 60000L;

        public LocalTime deadlineTime() {
            return LocalTime.parse(deadline.trim());
        }
    }

    @Getter
    @Setter
    public static class Cors {
        private List<String> allowedOrigins = new ArrayList<>();
        private long maxAgeSeconds = 3600;
    }

    /** 外部系统集成（凭据加密与地图源标识）。 */
    @Getter
    @Setter
    public static class Integration {
        /**
         * 外部凭据的 AES-128-GCM 密钥。
         * 生产必须用环境变量 INTEGRATION_ENC_KEY 覆盖；支持 {@code base64:} 前缀的 16 字节原始密钥，
         * 否则按 SHA-256 截取前 16 字节派生。密钥变更会导致已存密文无法解密，需重新写入凭据。
         */
        private String encKey = "pcxx-road-occupy-integration-dev-key-please-change";

        /** 厂区地图源在凭据表中的系统标识。 */
        private String mapSystemCode = "CHUNENG_MAP";

        /** 地图数据接口基址（源系统 map 服务，默认端口 8088）。 */
        private String mapApiBase = "http://115.159.67.12:8088";

        /** 登录鉴权接口基址（源系统 user 服务，默认端口 8081）。 */
        private String mapAuthBase = "http://115.159.67.12:8081";

        /** 源系统项目 id（武汉楚能二期项目）。 */
        private String mapProjectId = "P000000086";

        /** 源系统地图版本 id（v6）。 */
        private long mapVersionId = 166L;

        /** 源系统地图缓存秒数，避免每次打开页面都去登录拉数据。 */
        private long mapCacheSeconds = 600L;

        /** 拉取失败后的冷却秒数，期间直接用本地兜底数据，避免页面被外网超时拖住。 */
        private long mapFailureCooldownSeconds = 60L;
    }
}
