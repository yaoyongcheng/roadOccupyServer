package com.pcxx.roadoccupy.service;

import java.io.BufferedReader;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.security.KeyFactory;
import java.security.PublicKey;
import java.security.spec.X509EncodedKeySpec;
import java.util.ArrayList;
import java.util.Base64;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

import javax.crypto.Cipher;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Component;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.pcxx.roadoccupy.config.AppProperties;
import com.pcxx.roadoccupy.vo.CredentialSecretVO;

/**
 * 源系统（武汉楚能二期项目地图）的只读客户端。
 * <p>
 * 凭据由 {@link CredentialService} 解密后传入，不缓存明文；登录拿到令牌后
 * 依次拉取地块、路线、路名点位。所有请求都有短超时，失败抛
 * {@link SourceUnavailableException}，由调用方回退本地底图。
 */
@Component
public class SourceMapClient {

    private static final Logger log = LoggerFactory.getLogger(SourceMapClient.class);
    private static final int CONNECT_TIMEOUT_MS = 3500;
    private static final int READ_TIMEOUT_MS = 8000;
    private static final int PAGE_SIZE = 100;

    private final AppProperties properties;
    private final ObjectMapper objectMapper;

    public SourceMapClient(AppProperties properties, ObjectMapper objectMapper) {
        this.properties = properties;
        this.objectMapper = objectMapper;
    }

    /** 源系统不可用（网络、鉴权、数据格式异常），调用方应回退本地数据。 */
    public static class SourceUnavailableException extends RuntimeException {
        public SourceUnavailableException(String message, Throwable cause) {
            super(message, cause);
        }

        public SourceUnavailableException(String message) {
            super(message);
        }
    }

    /** 一次完整的源系统地图快照（原始 JSON 节点，不含任何凭据）。 */
    public static class RawMap {
        public final List<JsonNode> polygons = new ArrayList<>();
        public final List<JsonNode> polylines = new ArrayList<>();
        public final List<JsonNode> points = new ArrayList<>();
    }

    /** 源系统登录会话：一次同步共用同一个令牌，避免反复登录。 */
    public static class Session {
        private final String token;

        Session(String token) {
            this.token = token;
        }
    }

    /** 地图版本元数据（/map-versions/{id}）。 */
    public static class VersionInfo {
        public long id;
        public String projectId;
        public String projectName;
        public String versionName;
        public String description;
        public boolean active;
        public String updatedAt;
    }

    /** 版本预览图元数据（/map-version-pictures/version/{id}）。 */
    public static class PictureInfo {
        public long pictureId;
        public long versionId;
        public String name;
        public String url;
    }

    /** 登录并返回会话；调用方负责在同一个会话里取完全部资源。 */
    public Session open(CredentialSecretVO credential) {
        AppProperties.Integration conf = properties.getIntegration();
        String token = login(trimSlash(conf.getMapAuthBase()), credential.getAccount(),
                credential.getPassword());
        return new Session(token);
    }

    public RawMap fetch(CredentialSecretVO credential) {
        return fetch(open(credential));
    }

    public RawMap fetch(Session session) {
        AppProperties.Integration conf = properties.getIntegration();
        String apiBase = trimSlash(conf.getMapApiBase());
        String token = session.token;

        RawMap map = new RawMap();

        String query = "project_id=" + conf.getMapProjectId() + "&map_version_id=" + conf.getMapVersionId();
        int page = 1;
        int total = -1;
        while (total < 0 || map.polygons.size() < total) {
            JsonNode data = getJson(apiBase + "/api/map/polygons?page=" + page
                    + "&page_size=" + PAGE_SIZE + "&" + query, token);
            JsonNode list = data.path("list");
            if (!list.isArray() || list.size() == 0) {
                break;
            }
            total = data.path("total").asInt(list.size());
            for (JsonNode node : list) {
                map.polygons.add(node);
            }
            page += 1;
            if (page > 50) {
                break;
            }
        }

        JsonNode lines = getJson(apiBase + "/api/map/polylines?page=1&page_size=1000&" + query, token).path("list");
        if (lines.isArray()) {
            for (JsonNode node : lines) {
                map.polylines.add(node);
            }
        }

        JsonNode points = getJson(apiBase + "/api/map/points?" + query, token);
        if (points.isArray()) {
            for (JsonNode node : points) {
                map.points.add(node);
            }
        }

        if (map.polygons.isEmpty() && map.polylines.isEmpty()) {
            throw new SourceUnavailableException("源系统返回的地图数据为空");
        }
        log.info("源系统地图已拉取 polygons={} polylines={} points={}", map.polygons.size(),
                map.polylines.size(), map.points.size());
        return map;
    }

    /** 版本元数据；取不到返回 null（不阻断同步）。 */
    public VersionInfo version(Session session, long versionId) {
        try {
            JsonNode data = getJson(trimSlash(properties.getIntegration().getMapApiBase())
                    + "/api/map/map-versions/" + versionId, session.token);
            VersionInfo info = new VersionInfo();
            info.id = data.path("id").asLong(versionId);
            info.projectId = data.path("project_id").asText("");
            info.projectName = data.path("project_name").asText("");
            info.versionName = data.path("version_name").asText("");
            info.description = data.path("description").asText("");
            info.active = data.path("is_use").asInt(0) == 1;
            info.updatedAt = data.path("updated_at").asText("");
            return info;
        } catch (RuntimeException ex) {
            log.warn("源系统版本元数据读取失败，按版本号继续：{}", ex.getMessage());
            return null;
        }
    }

    /** 版本预览图元数据；没有截图时返回 null（不阻断同步）。 */
    public PictureInfo picture(Session session, long versionId) {
        try {
            JsonNode data = getJson(trimSlash(properties.getIntegration().getMapApiBase())
                    + "/api/map/map-version-pictures/version/" + versionId, session.token);
            if (!data.isObject() || data.isNull()) {
                return null;
            }
            PictureInfo info = new PictureInfo();
            info.pictureId = data.path("id").asLong(0);
            info.versionId = data.path("map_version_id").asLong(versionId);
            info.name = data.path("picture_name").asText("");
            info.url = data.path("map_version_picture").asText("");
            return info.url.isEmpty() ? null : info;
        } catch (RuntimeException ex) {
            log.warn("源系统版本预览图不存在，跳过：{}", ex.getMessage());
            return null;
        }
    }

    /** 下载预览图二进制（PNG）。 */
    public byte[] image(Session session, PictureInfo picture) {
        return download(picture.url, session.token);
    }

    /* ------------------------------- 登录流程 ------------------------------- */

    private String login(String authBase, String account, String password) {
        try {
            String body = "{\"username\":" + objectMapper.writeValueAsString(account)
                    + ",\"password\":" + objectMapper.writeValueAsString(password) + "}";
            String encrypted = rsaEncrypt(fetchPublicKey(authBase), body);
            Map<String, Object> payload = new LinkedHashMap<>();
            payload.put("encrypted_data", encrypted);
            String requestBody = objectMapper.writeValueAsString(payload);

            JsonNode data = postJson(authBase + "/api/user/auth/login", requestBody);
            String token = data.path("access_token").asText("");
            if (token.isEmpty()) {
                throw new SourceUnavailableException("源系统登录未返回 access_token");
            }
            return token;
        } catch (SourceUnavailableException ex) {
            throw ex;
        } catch (Exception ex) {
            throw new SourceUnavailableException("源系统登录失败", ex);
        }
    }

    private String fetchPublicKey(String authBase) {
        JsonNode data = getJson(authBase + "/api/user/auth/public-key", null);
        String pem = data.path("public_key").asText("");
        if (pem.isEmpty()) {
            throw new SourceUnavailableException("源系统未返回 RSA 公钥");
        }
        return pem;
    }

    /** jsencrypt 用 RSA/ECB/PKCS1Padding 加密 JSON 串，这里保持一致。 */
    private String rsaEncrypt(String pem, String plain) throws Exception {
        String base64 = pem.replaceAll("-----BEGIN (.*)-----", "")
                .replaceAll("-----END (.*)-----", "")
                .replaceAll("\\s", "");
        byte[] der = Base64.getDecoder().decode(base64);
        PublicKey key = KeyFactory.getInstance("RSA").generatePublic(new X509EncodedKeySpec(der));
        Cipher cipher = Cipher.getInstance("RSA/ECB/PKCS1Padding");
        cipher.init(Cipher.ENCRYPT_MODE, key);
        return Base64.getEncoder().encodeToString(cipher.doFinal(plain.getBytes(StandardCharsets.UTF_8)));
    }

    /* ------------------------------- HTTP 基础 ------------------------------- */

    private JsonNode getJson(String url, String token) {
        return request(url, "GET", null, token);
    }

    /** 图片这类二进制资源：直接读流，不走 JSON 解析。 */
    private byte[] download(String url, String token) {
        HttpURLConnection conn = null;
        try {
            conn = (HttpURLConnection) new URL(url).openConnection();
            conn.setRequestMethod("GET");
            conn.setConnectTimeout(CONNECT_TIMEOUT_MS);
            conn.setReadTimeout(READ_TIMEOUT_MS * 3);
            conn.setRequestProperty("Authorization", token.startsWith("Bearer ") ? token : "Bearer " + token);
            // 源系统原地覆盖同一个预览图地址（id 不变、文件名按截图时间变），
            // 中间层一旦缓存就会「同步了还是旧图」，这里显式禁用缓存
            conn.setUseCaches(false);
            conn.setRequestProperty("Cache-Control", "no-cache");
            conn.setRequestProperty("Pragma", "no-cache");
            int status = conn.getResponseCode();
            if (status >= 400) {
                throw new SourceUnavailableException("源系统图片返回 HTTP " + status);
            }
            try (InputStream in = conn.getInputStream();
                    ByteArrayOutputStream out = new ByteArrayOutputStream(Math.max(8192, conn.getContentLength()))) {
                byte[] buffer = new byte[8192];
                int read;
                while ((read = in.read(buffer)) > 0) {
                    out.write(buffer, 0, read);
                }
                return out.toByteArray();
            }
        } catch (IOException ex) {
            throw new SourceUnavailableException("源系统图片下载失败：" + url, ex);
        } finally {
            if (conn != null) {
                conn.disconnect();
            }
        }
    }

    private JsonNode postJson(String url, String body) {
        return request(url, "POST", body, null);
    }

    private JsonNode request(String url, String method, String body, String token) {
        HttpURLConnection conn = null;
        try {
            conn = (HttpURLConnection) new URL(url).openConnection();
            conn.setRequestMethod(method);
            conn.setConnectTimeout(CONNECT_TIMEOUT_MS);
            conn.setReadTimeout(READ_TIMEOUT_MS);
            conn.setRequestProperty("Accept", "application/json");
            if (token != null && !token.isEmpty()) {
                conn.setRequestProperty("Authorization", token.startsWith("Bearer ") ? token : "Bearer " + token);
            }
            if (body != null) {
                conn.setDoOutput(true);
                conn.setRequestProperty("Content-Type", "application/json;charset=UTF-8");
                try (OutputStream out = conn.getOutputStream()) {
                    out.write(body.getBytes(StandardCharsets.UTF_8));
                }
            }
            int status = conn.getResponseCode();
            InputStream stream = status >= 400 ? conn.getErrorStream() : conn.getInputStream();
            String text = readAll(stream);
            if (status >= 400) {
                throw new SourceUnavailableException("源系统返回 HTTP " + status);
            }
            JsonNode root = objectMapper.readTree(text);
            int code = root.path("code").asInt(200);
            if (code != 200) {
                throw new SourceUnavailableException("源系统业务码 " + code + "：" + root.path("message").asText(""));
            }
            return root.path("data");
        } catch (SourceUnavailableException ex) {
            throw ex;
        } catch (IOException ex) {
            throw new SourceUnavailableException("源系统请求失败：" + url, ex);
        } finally {
            if (conn != null) {
                conn.disconnect();
            }
        }
    }

    private String readAll(InputStream stream) throws IOException {
        if (stream == null) {
            return "";
        }
        StringBuilder builder = new StringBuilder();
        try (BufferedReader reader = new BufferedReader(new InputStreamReader(stream, StandardCharsets.UTF_8))) {
            String line;
            while ((line = reader.readLine()) != null) {
                builder.append(line);
            }
        }
        return builder.toString();
    }

    private String trimSlash(String value) {
        String url = value == null ? "" : value.trim();
        while (url.endsWith("/")) {
            url = url.substring(0, url.length() - 1);
        }
        return url;
    }
}
