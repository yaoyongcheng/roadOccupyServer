package com.pcxx.roadoccupy.support;

import java.nio.charset.StandardCharsets;
import java.security.GeneralSecurityException;
import java.security.MessageDigest;
import java.security.SecureRandom;
import java.util.Base64;

import javax.crypto.Cipher;
import javax.crypto.spec.GCMParameterSpec;
import javax.crypto.spec.SecretKeySpec;

import com.pcxx.roadoccupy.common.ApiException;
import com.pcxx.roadoccupy.common.ErrorCode;

/**
 * 外部系统凭据的对称加密（AES-128-GCM）。
 * <p>
 * 密文格式：{@code v1:Base64(12 字节 IV || 密文 || 16 字节 GCM Tag)}。
 * 前缀保留版本号，将来轮换算法时可按前缀区分解密路径。
 * 密钥只来自配置 {@code app.integration.enc-key}，绝不入库、不落日志。
 * <p>
 * 密钥长度固定 16 字节（AES-128）：运行环境 JDK 8u144 未开启 unlimited 策略，
 * AES-256 会抛 Illegal key size；GCM 模式下 128 位密钥仍是强加密，
 * 且固定长度保证密钥在任何机器上派生结果一致，不会因策略差异解不开历史密文。
 */
public final class CredentialCipher {

    private static final String PREFIX = "v1:";
    private static final int IV_BYTES = 12;
    private static final int KEY_BYTES = 16;
    private static final int TAG_BITS = 128;
    private static final String TRANSFORMATION = "AES/GCM/NoPadding";

    private static final SecureRandom RANDOM = new SecureRandom();

    private final SecretKeySpec key;

    public CredentialCipher(String rawKey) {
        this.key = new SecretKeySpec(deriveKey(rawKey), "AES");
    }

    /**
     * 密钥派生：{@code base64:} 前缀表示直接使用解码后的 16 字节；
     * 其余按 UTF-8 取 SHA-256 摘要并截取前 16 字节，保证任意长度配置都能得到固定密钥。
     */
    private static byte[] deriveKey(String rawKey) {
        if (rawKey == null || rawKey.trim().isEmpty()) {
            throw new IllegalStateException("app.integration.enc-key 未配置，外部凭据无法加解密");
        }
        String value = rawKey.trim();
        try {
            if (value.startsWith("base64:")) {
                byte[] decoded = Base64.getDecoder().decode(value.substring("base64:".length()));
                if (decoded.length != KEY_BYTES) {
                    throw new IllegalStateException("app.integration.enc-key 的 base64 值必须是 16 字节");
                }
                return decoded;
            }
            byte[] digest = MessageDigest.getInstance("SHA-256").digest(value.getBytes(StandardCharsets.UTF_8));
            byte[] key = new byte[KEY_BYTES];
            System.arraycopy(digest, 0, key, 0, KEY_BYTES);
            return key;
        } catch (GeneralSecurityException ex) {
            throw new IllegalStateException("凭据加密密钥初始化失败", ex);
        }
    }

    public String encrypt(String plain) {
        if (plain == null || plain.isEmpty()) {
            throw new IllegalArgumentException("待加密内容不能为空");
        }
        byte[] iv = new byte[IV_BYTES];
        RANDOM.nextBytes(iv);
        try {
            Cipher cipher = Cipher.getInstance(TRANSFORMATION);
            cipher.init(Cipher.ENCRYPT_MODE, key, new GCMParameterSpec(TAG_BITS, iv));
            byte[] body = cipher.doFinal(plain.getBytes(StandardCharsets.UTF_8));
            byte[] out = new byte[iv.length + body.length];
            System.arraycopy(iv, 0, out, 0, iv.length);
            System.arraycopy(body, 0, out, iv.length, body.length);
            return PREFIX + Base64.getEncoder().encodeToString(out);
        } catch (GeneralSecurityException ex) {
            throw new ApiException(ErrorCode.INTERNAL_ERROR, "凭据加密失败");
        }
    }

    public String decrypt(String payload) {
        if (payload == null || !payload.startsWith(PREFIX)) {
            throw new ApiException(ErrorCode.INTERNAL_ERROR, "凭据密文格式不受支持");
        }
        try {
            byte[] raw = Base64.getDecoder().decode(payload.substring(PREFIX.length()));
            if (raw.length <= IV_BYTES) {
                throw new ApiException(ErrorCode.INTERNAL_ERROR, "凭据密文长度异常");
            }
            byte[] iv = new byte[IV_BYTES];
            System.arraycopy(raw, 0, iv, 0, IV_BYTES);
            byte[] body = new byte[raw.length - IV_BYTES];
            System.arraycopy(raw, IV_BYTES, body, 0, body.length);
            Cipher cipher = Cipher.getInstance(TRANSFORMATION);
            cipher.init(Cipher.DECRYPT_MODE, key, new GCMParameterSpec(TAG_BITS, iv));
            return new String(cipher.doFinal(body), StandardCharsets.UTF_8);
        } catch (GeneralSecurityException ex) {
            // 认证标签不匹配：密钥不对或密文被篡改，统一按内部错误处理，不泄露细节
            throw new ApiException(ErrorCode.INTERNAL_ERROR, "凭据解密失败，请检查加密密钥是否变更");
        }
    }

    /** 掩码：保留首尾各 2 位，中间用 * 代替，用于接口回显与日志。 */
    public static String mask(String plain) {
        if (plain == null || plain.isEmpty()) {
            return "";
        }
        if (plain.length() <= 4) {
            return "****";
        }
        return plain.substring(0, 2) + "****" + plain.substring(plain.length() - 2);
    }
}
