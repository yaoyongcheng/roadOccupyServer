package web

import "net/http"

// adminMapEditorLaunch 获取地图编辑器免登录会话（仅超级管理员）。
// 返回的 token / userInfo / permissions 由管理台桥接页写入编辑器本地会话后跳转目标菜单。
func (a *App) adminMapEditorLaunch(w http.ResponseWriter, r *http.Request) {
	handle(w, r, func() (any, error) {
		return a.MapEditor.Launch(r.Context())
	})
}
