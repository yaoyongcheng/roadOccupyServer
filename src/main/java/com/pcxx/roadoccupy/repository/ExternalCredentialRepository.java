package com.pcxx.roadoccupy.repository;

import java.util.Optional;

import org.springframework.data.jpa.repository.JpaRepository;

import com.pcxx.roadoccupy.domain.entity.ExternalCredential;

public interface ExternalCredentialRepository extends JpaRepository<ExternalCredential, Long> {

    Optional<ExternalCredential> findBySystemCode(String systemCode);
}
