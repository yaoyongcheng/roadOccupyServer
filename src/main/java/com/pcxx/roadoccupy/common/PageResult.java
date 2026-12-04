package com.pcxx.roadoccupy.common;

import java.util.List;

import org.springframework.data.domain.Page;

import lombok.Getter;

/** 分页结果。 */
@Getter
public class PageResult<T> {

    private final List<T> items;
    private final int page;
    private final int size;
    private final long total;
    private final int totalPages;
    private final boolean hasNext;

    private PageResult(List<T> items, int page, int size, long total, int totalPages, boolean hasNext) {
        this.items = items;
        this.page = page;
        this.size = size;
        this.total = total;
        this.totalPages = totalPages;
        this.hasNext = hasNext;
    }

    public static <T> PageResult<T> of(Page<T> page) {
        return new PageResult<>(page.getContent(), page.getNumber(), page.getSize(), page.getTotalElements(),
                page.getTotalPages(), page.hasNext());
    }

    public static <T> PageResult<T> of(List<T> items, int page, int size, long total) {
        int totalPages = size <= 0 ? 0 : (int) Math.ceil((double) total / size);
        return new PageResult<>(items, page, size, total, totalPages, page + 1 < totalPages);
    }
}
