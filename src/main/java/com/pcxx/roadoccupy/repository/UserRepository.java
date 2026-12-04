package com.pcxx.roadoccupy.repository;

import java.util.Optional;

import org.springframework.data.jpa.repository.JpaRepository;

import com.pcxx.roadoccupy.domain.entity.User;

public interface UserRepository extends JpaRepository<User, Long> {

    Optional<User> findByAccount(String account);

    boolean existsByAccount(String account);
}
