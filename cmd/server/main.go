// Command server 启动 HTTP 服务，是 Java 版 RoadOccupyApplication 的等价实现。
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"roadoccupy.local/server/internal/config"
	"roadoccupy.local/server/internal/data"
	"roadoccupy.local/server/internal/project"
	"roadoccupy.local/server/internal/svc"
	"roadoccupy.local/server/internal/web"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("配置校验失败：%v", err)
	}

	registry, err := project.Load(cfg.ProjectConfigPath)
	if err != nil {
		log.Fatalf("项目配置加载失败：%v", err)
	}
	project.SetRegistry(registry)

	store, err := data.Open(cfg)
	if err != nil {
		log.Fatalf("数据库连接失败：%v", err)
	}
	defer store.Close()

	// 为每个启用项目补齐内置流程节点与默认图例基线（幂等，不覆盖已有配置）。
	for _, item := range registry.EnabledProjects() {
		code := item.Code
		if err := store.Write(context.Background(), func(ex data.Ex) error {
			return data.EnsureProjectBaseline(context.Background(), ex, code)
		}); err != nil {
			log.Fatalf("项目 %s 基线数据初始化失败：%v", code, err)
		}
	}
	log.Printf("项目配置加载完成：默认项目 %s，启用项目 %d 个", registry.DefaultCode, len(registry.EnabledProjects()))

	credentials, err := svc.NewCredentialService(store, cfg)
	if err != nil {
		log.Fatalf("外部凭据加密器初始化失败：%v", err)
	}
	client := svc.NewSourceMapClient(cfg)
	sourceMap := svc.NewSourceMapService(cfg, credentials, client)
	snapshots := svc.NewMapSnapshotService(cfg, credentials, client, sourceMap, store)
	roads := svc.NewRoadCatalog(store, sourceMap, snapshots)
	snapshots.SetRoads(roads)

	tokens := svc.NewJwtProvider(cfg)
	conflict := svc.NewConflictService(store, roads, cfg)
	mapper := svc.NewApplicationMapper(roads)
	sequence := svc.NewSequenceService(store)
	applications := svc.NewApplicationService(store, roads, sequence, conflict, mapper, cfg)

	app := &web.App{
		Cfg:         cfg,
		Tokens:      tokens,
		Auth:        svc.NewAuthService(store, tokens),
		Users:       svc.NewUserService(store),
		Apps:        applications,
		Complaints:  svc.NewComplaintService(store, mapper, cfg),
		Groups:      svc.NewConflictGroupService(conflict, mapper, roads),
		Maps:        svc.NewMapService(store, roads, sourceMap, snapshots, conflict),
		Snapshots:   snapshots,
		Credentials: credentials,
		Reasons:     svc.NewReasonHistoryService(store),
		Admin:       svc.NewAdminService(store, cfg, snapshots),
		MapEditor:   svc.NewMapEditorService(cfg),
		Store:       store,
	}

	server := &http.Server{
		Addr:              ":" + strconv.Itoa(cfg.ServerPort),
		Handler:           app.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	log.Printf("水平交通临时占道服务已启动，端口 %d（数据库 %s:%d/%s）",
		cfg.ServerPort, cfg.DBHost, cfg.DBPort, cfg.DBName)

	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP 服务启动失败：%v", err)
		}
	}()

	// 与 spring.lifecycle.timeout-per-shutdown-phase 一致：优雅停机
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("优雅停机失败：%v", err)
	} else {
		log.Printf("服务已停止")
	}
}
