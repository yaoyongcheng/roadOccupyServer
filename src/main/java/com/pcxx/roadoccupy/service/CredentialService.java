package com.pcxx.roadoccupy.service;

import java.time.LocalDateTime;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.StringUtils;

import com.pcxx.roadoccupy.common.ApiException;
import com.pcxx.roadoccupy.config.AppProperties;
import com.pcxx.roadoccupy.domain.entity.ExternalCredential;
import com.pcxx.roadoccupy.dto.CredentialSaveRequest;
import com.pcxx.roadoccupy.repository.ExternalCredentialRepository;
import com.pcxx.roadoccupy.support.CredentialCipher;
import com.pcxx.roadoccupy.vo.CredentialSecretVO;
import com.pcxx.roadoccupy.vo.CredentialVO;

/**
 * 外部系统凭据的存取。
 * <p>
 * 写入即加密，读取分两种：默认只回状态与掩码；需要真正调用外部系统时才解密，
 * 且解密动作会写一条审计日志（记录操作人、系统标识、时间，不记录凭据本身）。
 */
@Service
public class CredentialService {

    private static final Logger log = LoggerFactory.getLogger(CredentialService.class);

    private final ExternalCredentialRepository repository;
    private final CredentialCipher cipher;

    public CredentialService(ExternalCredentialRepository repository, AppProperties properties) {
        this.repository = repository;
        this.cipher = new CredentialCipher(properties.getIntegration().getEncKey());
    }

    /** 新建或覆盖某个系统的凭据。 */
    @Transactional
    public CredentialVO save(String systemCode, CredentialSaveRequest request, String operator) {
        String code = normalizeCode(systemCode);
        LocalDateTime now = LocalDateTime.now();
        ExternalCredential entity = repository.findBySystemCode(code).orElseGet(() -> {
            ExternalCredential created = new ExternalCredential();
            created.setSystemCode(code);
            created.setKeyVersion((short) 1);
            created.setCreatedAt(now);
            return created;
        });
        entity.setSystemName(request.getSystemName().trim());
        entity.setBaseUrl(trimTrailingSlash(request.getBaseUrl()));
        entity.setAccountCipher(cipher.encrypt(request.getAccount().trim()));
        entity.setPasswordCipher(cipher.encrypt(request.getPassword()));
        if (request.getEnabled() != null) {
            entity.setEnabled(request.getEnabled());
        }
        entity.setUpdatedAt(now);
        entity.setUpdatedBy(operator);
        repository.save(entity);
        log.info("外部凭据已更新 systemCode={} operator={} baseUrl={}", code, operator, entity.getBaseUrl());
        return toVO(entity);
    }

    /** 状态查询：只回掩码，用于前端确认「已配置」。 */
    @Transactional(readOnly = true)
    public CredentialVO status(String systemCode) {
        ExternalCredential entity = repository.findBySystemCode(normalizeCode(systemCode))
                .orElseThrow(() -> ApiException.notFound("尚未配置该系统凭据"));
        return toVO(entity);
    }

    /** 是否存在可用凭据（集成流程用，不解密）。 */
    @Transactional(readOnly = true)
    public boolean configured(String systemCode) {
        return repository.findBySystemCode(normalizeCode(systemCode)).map(ExternalCredential::isEnabled)
                .orElse(false);
    }

    /**
     * 解密读取。调用方必须是服务端集成流程，或显式请求查看；
     * 无论哪种都会留下审计日志（不含凭据内容）。
     */
    @Transactional(readOnly = true)
    public CredentialSecretVO resolve(String systemCode, String operator, String scene) {
        ExternalCredential entity = repository.findBySystemCode(normalizeCode(systemCode))
                .orElseThrow(() -> ApiException.notFound("尚未配置该系统凭据"));
        if (!entity.isEnabled()) {
            throw ApiException.state("该系统凭据已停用");
        }
        log.info("外部凭据被读取 systemCode={} operator={} scene={}", entity.getSystemCode(), operator, scene);
        return CredentialSecretVO.builder()
                .systemCode(entity.getSystemCode())
                .systemName(entity.getSystemName())
                .baseUrl(entity.getBaseUrl())
                .account(cipher.decrypt(entity.getAccountCipher()))
                .password(cipher.decrypt(entity.getPasswordCipher()))
                .updatedAt(entity.getUpdatedAt())
                .build();
    }

    /** 系统标识统一成大写，避免 CHUNENG_MAP / chuneng_map 存成两条。 */
    public static String normalizeCode(String systemCode) {
        if (!StringUtils.hasText(systemCode)) {
            throw ApiException.invalid("系统标识不能为空");
        }
        return systemCode.trim().toUpperCase();
    }

    private CredentialVO toVO(ExternalCredential entity) {
        return CredentialVO.builder()
                .systemCode(entity.getSystemCode())
                .systemName(entity.getSystemName())
                .baseUrl(entity.getBaseUrl())
                .accountMasked(CredentialCipher.mask(cipher.decrypt(entity.getAccountCipher())))
                .configured(true)
                .enabled(entity.isEnabled())
                .keyVersion(entity.getKeyVersion())
                .updatedAt(entity.getUpdatedAt())
                .updatedBy(entity.getUpdatedBy())
                .build();
    }

    private String trimTrailingSlash(String url) {
        String value = url.trim();
        while (value.endsWith("/")) {
            value = value.substring(0, value.length() - 1);
        }
        return value;
    }
}
