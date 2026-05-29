// Package i18n provides multi-language string support.
package i18n

import "fmt"

// I18n holds translations for a given language.
type I18n struct {
	lang string
}

// New creates an I18n instance. Supported langs: "zh", "en".
func New(lang string) *I18n {
	if lang != "zh" && lang != "en" {
		lang = "zh"
	}
	return &I18n{lang: lang}
}

// SetLang changes the active language. Supported: "zh", "en".
func (i *I18n) SetLang(lang string) {
	if lang == "zh" || lang == "en" {
		i.lang = lang
	}
}

// T returns the translation for key in the configured language.
func (i *I18n) T(key string) string {
	if m, ok := dict[key]; ok {
		if v, ok2 := m[i.lang]; ok2 {
			return v
		}
		return m["zh"] // fallback
	}
	return key
}

// Tf formats a translated string with arguments.
func (i *I18n) Tf(key string, args ...any) string {
	return fmt.Sprintf(i.T(key), args...)
}

var dict = map[string]map[string]string{
	"help_title": {
		"zh": "Limi Connect 指令帮助",
		"en": "Limi Connect Command Help",
	},
	"msg_help_no_match": {
		"zh": "没有找到与 `%s` 匹配的指令。请尝试其他关键词，或直接输入 `/help` 查看全部。",
		"en": "No commands match `%s`. Try a different keyword, or use `/help` to see all commands.",
	},
	"msg_help_suggest_cmd": {
		"zh": "没有找到 `%s`。您是否想查看: %s？",
		"en": "No command found for `%s`. Did you mean: %s?",
	},
	"msg_help_aliases": {
		"zh": "别名: %s",
		"en": "Aliases: %s",
	},
	"help_new": {
		"zh": "• /new [ -n 名称 ] [ -t 类型 ] — 创建并启动新会话（不指定名称则自动生成；无效类型会提示可用选项）",
		"en": "• /new [ -n name ] [ -t type ] — Create and start a new session (auto-named; invalid types show available options)",
	},
	"help_list": {
		"zh": "• /list [排序|过滤] — 查看所有会话（排序: name/state/oldest/activity；过滤: running/idle/stopped/interrupted/waitingapproval/project:<名称>/tag:<标签>）",
		"en": "• /list [sort|filter] — List all sessions (sort: name/state/oldest/activity; filter: running/idle/stopped/interrupted/waitingapproval/project:<name>/tag:<tag>)",
	},
	"help_attach": {
		"zh": "• /attach [ID] — 接管会话（获取最近输出 + 实时流；只有一个活跃会话时自动选中）",
		"en": "• /attach [ID] — Attach to a session (recent output + live stream; auto-targets single active session)",
	},
	"help_stop": {
		"zh": "• /stop [ID] — 停止会话（默认当前活跃会话）",
		"en": "• /stop [ID] — Stop a session (default: current active)",
	},
	"help_current": {
		"zh": "• /current — 查看当前活跃会话",
		"en": "• /current — Show active session",
	},
	"help_session": {
		"zh": "• /session [ID/name] — 查看会话完整详细信息（ID、状态、模型、命令数、输出数等）",
		"en": "• /session [ID/name] — Show comprehensive session details (ID, state, model, command/output counts, etc.)",
	},
	"help_project": {
		"zh": "• /project list | switch <name> | new <name> [-d dir] — 项目管理",
		"en": "• /project list | switch <name> | new <name> [-d dir] — Project management",
	},
	"help_help": {
		"zh": "• /help — 显示帮助",
		"en": "• /help — Show help",
	},
	"help_raw": {
		"zh": "直接输入文本将发送给当前活跃会话。",
		"en": "Type text directly to send to the current active session.",
	},
	"err_invalid_input": {
		"zh": "输入无效: %v\n\n尝试: `/help` 查看指令用法。\n\n",
		"en": "Invalid input: %v\n\nTry: `/help` to see command usage.",
	},
	"err_input_too_long": {
		"zh": "输入长度超过限制（最多 %d 个字符）\n\n建议: 将内容拆分成多条消息发送。",
		"en": "Input exceeds maximum length (%d characters)\n\nSuggestion: split into multiple shorter messages.",
	},
	"err_input_null": {
		"zh": "输入包含非法空字节\n\n建议: 移除文本中的 \x00 字符后重试。",
		"en": "Input contains null bytes\n\nSuggestion: remove \x00 characters from your input and retry.",
	},
	"err_rate_limited": {
		"zh": "操作过于频繁，请稍后再试: %v\n\n建议: 等待几秒后重试，或使用 `/queue` 查看当前队列。\n\n",
		"en": "Rate limited, please try again later: %v\n\nSuggestion: wait a few seconds and retry, or use `/queue` to check the current queue.",
	},
	"err_unknown_cmd": {
		"zh": "请输入指令或内容。\n\n可用 `/help` 查看所有指令。",
		"en": "Please enter a command or message.\n\nUse `/help` to see all commands.",
	},
	"err_create_session": {
		"zh": "创建会话失败: %v\n\n尝试: `/doctor` 诊断系统状态，或稍后再试",
		"en": "Failed to create session: %v\n\nTry: `/doctor` to diagnose, or retry later",
	},
	"err_create_session_agent": {
		"zh": "创建会话失败: agent 类型 `%s` 不可用。可用类型: %s\n\n尝试: `/provider list` 查看可用类型。",
		"en": "Failed to create session: agent type `%s` is not available. Available: %s\n\nTry: `/provider list` to see available types.",
	},
	"err_start_session": {
		"zh": "会话创建成功，但启动失败: %v\n\n尝试: `/doctor` 诊断系统状态，或检查 agent 配置。",
		"en": "Session created but failed to start: %v\n\nTry: `/doctor` to diagnose, or check agent configuration.",
	},
	"msg_session_created": {
		"zh": "会话 **%s** 已创建并启动\nID: `%s`\nAgent: %s\n状态: Running",
		"en": "Session **%s** created and started\nID: `%s`\nAgent: %s\nStatus: Running",
	},
	"msg_new_footer": {
		"zh": "---\n\n💡 直接输入命令或消息即可开始交互",
		"en": "---\n\n💡 Type commands or messages to start interacting",
	},
	"err_list_sessions": {
		"zh": "获取会话列表失败: %v\n\n尝试: 稍后再试，或 `/doctor` 查看系统状态",
		"en": "Failed to list sessions: %v\n\nTry: retry later, or `/doctor` for system status",
	},
	"msg_no_sessions": {
		"zh": "当前没有会话。\n\n快速开始: 输入 `/new` 创建会话，`/welcome` 查看新手引导。",
		"en": "No sessions yet.\n\nQuick start: type `/new` to create a session, or `/welcome` for a guided tour.",
	},
	"msg_session_list_title": {
		"zh": "**会话列表 (%d)**",
		"en": "**Session List (%d)**",
	},
	"msg_list_none_state": {
		"zh": "没有状态为 `%s` 的会话。尝试 `/list` 查看全部。",
		"en": "No sessions in state `%s`. Try `/list` for all sessions.",
	},
	"msg_list_none_project": {
		"zh": "没有属于项目 `%s` 的会话。尝试 `/list` 查看全部。",
		"en": "No sessions in project `%s`. Try `/list` for all sessions.",
	},
	"msg_list_none_tag": {
		"zh": "没有标签匹配 `%s` 的会话。尝试 `/tags` 查看可用标签。",
		"en": "No sessions match tag `%s`. Try `/tags` to see available tags.",
	},
	"err_list_invalid": {
		"zh": "无效的列表选项: `%s`\n\n排序方式: `name` · `state` · `oldest` · `activity`\n过滤器: `running` · `idle` · `stopped` · `interrupted` · `waitingapproval` · `project:<名称>` · `tag:<标签>`",
		"en": "Invalid list option: `%s`\n\nSort by: `name` · `state` · `oldest` · `activity`\nFilter: `running` · `idle` · `stopped` · `interrupted` · `waitingapproval` · `project:<name>` · `tag:<tag>`",
	},
	"msg_list_invalid_suggest": {
		"zh": "无效的列表选项 `%s`。您是不是想输入 `%s`？\n\n排序方式: `name` · `state` · `oldest` · `activity`\n过滤器: `running` · `idle` · `stopped` · `interrupted` · `waitingapproval` · `project:<名称>` · `tag:<标签>`",
		"en": "Invalid list option `%s`. Did you mean `%s`?\n\nSort by: `name` · `state` · `oldest` · `activity`\nFilter: `running` · `idle` · `stopped` · `interrupted` · `waitingapproval` · `project:<name>` · `tag:<tag>`",
	},
	"msg_list_filter": {
		"zh": "筛选: %s",
		"en": "Filter: %s",
	},
	"msg_help_footer": {
		"zh": "---\n\n💡 新用户输入 /welcome 查看快速入门，/shortcuts 查看所有别名\n\n",
		"en": "---\n\n💡 New to this? Try /welcome for a quick start, /shortcuts for aliases",
	},
	"msg_list_sort": {
		"zh": "排序: %s",
		"en": "Sort: %s",
	},
	"msg_attach_usage": {
		"zh": "用法: /attach [会话ID或名称]（只有一个活跃会话时可省略）",
		"en": "Usage: /attach [session-id or name] (omit when only one active session exists)",
	},
	"err_session_not_found": {
		"zh": "会话不存在: %v\n\n尝试: `/find <名称>` 搜索名称，或 `/list` 查看全部会话。",
		"en": "Session not found: %v\n\nTry: `/find <name>` to search by name, or `/list` to see all sessions.",
	},
	"msg_session_not_found_suggest": {
		"zh": "未找到会话 `%s`。您是否想找: %s",
		"en": "Session `%s` not found. Did you mean: %s",
	},

	"err_start_failed": {
		"zh": "启动会话失败: %v\n\n尝试: `/doctor` 诊断系统状态，或检查 agent 配置",
		"en": "Failed to start session: %v\n\nTry: `/doctor` to diagnose, or check agent configuration",
	},
	"err_attach_failed": {
		"zh": "接管会话失败: %v\n\n尝试: `/list` 查看会话状态，`/restart <ID>` 重启已停止的会话",
		"en": "Failed to attach session: %v\n\nTry: `/list` to check state, `/restart <ID>` to resume stopped",
	},
	"msg_attached": {
		"zh": "已接管会话 **%s** (`%s`)\n状态: %s\n\n---\n%s",
		"en": "Attached to session **%s** (`%s`)\nStatus: %s\n\n---\n%s",
	},
	"msg_attach_footer": {
		"zh": "---\n\n💡 直接输入命令或消息即可继续交互",
		"en": "---\n\n💡 Type commands or messages to continue interacting",
	},
	"msg_stop_usage": {
		"zh": "用法: /stop [session-id/name|all]，省略参数则停止当前活跃会话，`all` 停止所有活跃会话",
		"en": "Usage: /stop [session-id/name|all]; omit arg to stop the active session, `all` stops all active sessions",
	},
	"err_stop_failed": {
		"zh": "停止会话失败: %v\n\n尝试: `/cancel <ID>` 发送中断信号强制停止",
		"en": "Failed to stop session: %v\n\nTry: `/cancel <ID>` to send an interrupt",
	},
	"msg_stopped": {
		"zh": "会话已停止",
		"en": "Session stopped",
	},
	"msg_stopped_active": {
		"zh": "当前会话已停止",
		"en": "Active session stopped",
	},
	"msg_stop_footer": {
		"zh": "---\n\n💡 使用 /start 重新启动，或使用 /list 查看剩余会话",
		"en": "---\n\n💡 Use /start to restart or /list to see remaining sessions",
	},
	"err_no_active_session": {
		"zh": "没有活跃的会话。\n\n尝试: `/new` 创建会话，`/restart` 恢复已停止的会话，或 `/last` 回到最近会话。",
		"en": "No active session.\n\nTry: `/new` to create one, `/restart` to resume stopped, or `/last` to return to the most recent.",
	},
	"hint_no_session": {
		"zh": "💡 提示：可以使用 `/new` 创建会话，`/last` 切换到最近会话，或 `/list` 查看所有会话。",
		"en": "💡 Hint: use `/new` to create a session, `/last` to switch to the most recent, or `/list` to see all sessions.",
	},
	"msg_raw_hint_waiting": {
		"zh": "---\n\n💡 当前所有会话都在等待审批。会话 **%s** (`%s`) 正在等待审批，请先使用 `/approve` 或 `/reject` 处理。",
		"en": "---\n\n💡 All sessions are waiting for approval. Session **%s** (`%s`) has a pending approval. Use `/approve` or `/reject` first.",
	},
	"msg_raw_hint_restart": {
		"zh": "---\n\n💡 没有运行中的会话。检测到已停止的会话 **%s** (`%s`)。可尝试 `/restart %s` 恢复，或使用 `/last` 切换到最近活跃的会话。",
		"en": "---\n\n💡 No running sessions. Found stopped session **%s** (`%s`). Try `/restart %s` to resume, or `/last` to switch to the most recent session.",
	},
	"msg_raw_waiting_approval": {
		"zh": "当前活跃会话 **%s** (`%s`) 正在等待审批。请先使用 `/approve` 发送命令或 `/reject` 拒绝请求，然后再输入新消息。",
		"en": "Active session **%s** (`%s`) is waiting for approval. Use `/approve` to send the pending command or `/reject` to cancel it before typing new messages.",
	},
	"err_send_command": {
		"zh": "发送命令失败: %v\n\n建议: 使用 `/status` 检查会话状态，或 `/doctor` 诊断连接。\n\n",
		"en": "Failed to send command: %v\n\nSuggestion: use `/status` to check session health, or `/doctor` to diagnose.",
	},
	"err_queue_full": {
		"zh": "会话正忙，命令队列已满。使用 `/queue` 查看队列，或 `/clear` 清空队列后重试。",
		"en": "Session is busy, command queue is full. Use `/queue` to inspect or `/clear` to drain, then retry.",
	},
	"msg_current": {
		"zh": "当前会话: **%s** (`%s`)%s\n状态: %s\nAgent: %s\n项目: %s\n工作目录: `%s`\n运行时间: %s\n队列: %s",
		"en": "Current session: **%s** (`%s`)%s\nStatus: %s\nAgent: %s\nProject: %s\nWorkspace: `%s`\nUptime: %s\nQueue: %s",
	},
	"msg_current_footer": {
		"zh": "---\n\n💡 使用 /attach 开始交互，/preview 查看最新输出",
		"en": "---\n\n💡 Use /attach to start interacting, /preview for latest output",
	},
	"msg_session_title": {
		"zh": "**会话详情: %s%s %s**",
		"en": "**Session Details: %s%s %s**",
	},
	"msg_session_id": {
		"zh": "ID: `%s`",
		"en": "ID: `%s`",
	},
	"msg_session_state": {
		"zh": "状态: %s",
		"en": "State: %s",
	},
	"msg_session_agent": {
		"zh": "Agent: %s",
		"en": "Agent: %s",
	},
	"msg_session_model": {
		"zh": "模型: %s",
		"en": "Model: %s",
	},
	"msg_session_mode": {
		"zh": "模式: %s",
		"en": "Mode: %s",
	},
	"msg_session_project": {
		"zh": "项目: %s",
		"en": "Project: %s",
	},
	"msg_session_workspace": {
		"zh": "工作目录: `%s`",
		"en": "Workspace: `%s`",
	},
	"msg_session_created_at": {
		"zh": "创建时间: %s",
		"en": "Created: %s",
	},
	"msg_session_updated_at": {
		"zh": "更新时间: %s",
		"en": "Updated: %s",
	},
	"msg_session_age": {
		"zh": "运行时长: %s",
		"en": "Age: %s",
	},
	"msg_session_commands": {
		"zh": "命令数: %d",
		"en": "Commands: %d",
	},
	"msg_session_outputs": {
		"zh": "输出数: %d",
		"en": "Outputs: %d",
	},
	"msg_session_queue": {
		"zh": "队列: %s",
		"en": "Queue: %s",
	},
	"msg_session_tags": {
		"zh": "标签: %s",
		"en": "Tags: %s",
	},
	"msg_session_footer": {
		"zh": "---\n\n💡 使用 /attach 附加会话，/preview 查看最新输出，/history 查看历史",
		"en": "---\n\n💡 Use /attach to attach, /preview for latest output, /history for command history",
	},
	"msg_project_usage": {
		"zh": "用法: /project [list|switch <name>|new <name>]，不指定参数则查看当前默认项目",
		"en": "Usage: /project [list|switch <name>|new <name>]; no arg shows current default project",
	},
	"msg_project_invalid_suggest": {
		"zh": "无效的项目子命令 `%s`。您是不是想输入 `%s`？\n\n可用: list, switch, new",
		"en": "Invalid project subcommand `%s`. Did you mean `%s`?\n\nAvailable: list, switch, new",
	},
	"msg_current_project": {
		"zh": "当前默认项目: **%s**\n工作目录: `%s`",
		"en": "Current default project: **%s**\nWorkspace: `%s`",
	},
	"msg_no_default_project": {
		"zh": "当前未设置默认项目。使用 `/project list` 查看可用项目，或 `/project switch <name>` 切换。",
		"en": "No default project set. Use `/project list` to see available projects, or `/project switch <name>` to set.",
	},
	"msg_project_switch_usage": {
		"zh": "用法: /project switch <name>",
		"en": "Usage: /project switch <name>",
	},
	"msg_project_new_usage": {
		"zh": "用法: /project new <name> [-d dir]",
		"en": "Usage: /project new <name> [-d dir]",
	},
	"msg_project_list_title": {
		"zh": "**项目列表**",
		"en": "**Project List**",
	},
	"msg_project_list_footer": {
		"zh": "---\n\n💡 使用 /project switch <名称> 切换默认项目",
		"en": "---\n\n💡 Use /project switch <name> to change the default project",
	},
	"msg_no_projects": {
		"zh": "当前没有配置项目。\n\n尝试: 检查配置文件中的 `projects` 部分，或使用 `/project <name>` 设置默认项目",
		"en": "No projects configured.\n\nTry: check the `projects` section in the config file, or use `/project <name>` to set a default",
	},
	"msg_project_switched": {
		"zh": "已切换默认项目到: **%s**",
		"en": "Default project switched to: **%s**",
	},
	"msg_project_created": {
		"zh": "项目 **%s** 已创建",
		"en": "Project **%s** created",
	},
	"msg_project_current_default": {
		"zh": " [当前默认]",
		"en": " [current default]",
	},
	"msg_project_workspace": {
		"zh": "工作目录",
		"en": "Workspace",
	},
	"err_project_not_found": {
		"zh": "项目不存在: %v\n\n尝试: `/project list` 查看所有项目。",
		"en": "Project not found: %v\n\nTry: `/project list` to see all projects.",
	},
	"err_list_projects": {
		"zh": "获取项目列表失败: %v\n\n尝试: 稍后再试，或  查看系统状态。\n\n",
		"en": "Failed to list projects: %v\n\nTry again later, or  to check system status.",
	},
	"err_create_project": {
		"zh": "创建项目失败: %v\n\n尝试:  查看已有项目，或确认项目名称唯一。",
		"en": "Failed to create project: %v\n\nTry:  to see existing projects, or verify the name is unique.",
	},
	"help_switch": {
		"zh": "• /switch [ID] — 切换当前活跃会话（只有一个活跃会话时自动选中）",
		"en": "• /switch [ID] — Switch active session (auto-targets single active session)",
	},
	"help_last": {
		"zh": "• /last — 快速切换到最近活跃的会话",
		"en": "• /last — Switch to the most recently active session",
	},
	"msg_switch_usage": {
		"zh": "用法: /switch [会话ID或名称]（只有一个活跃会话时可省略）",
		"en": "Usage: /switch [session-id or name] (omit when only one active session exists)",
	},
	"msg_switched": {
		"zh": "已切换活跃会话到 **%s** (`%s`)\n状态: %s",
		"en": "Active session switched to **%s** (`%s`)\nStatus: %s",
	},
	"msg_switch_footer": {
		"zh": "---\n\n💡 直接输入命令或消息即可继续交互",
		"en": "---\n\n💡 Type commands or messages to continue interacting",
	},
	"msg_switch_ambiguous": {
		"zh": "⚠️ 您的输入匹配了多个会话，已切换到第一个。如果这不是您想要的会话，请使用完整的会话ID。",
		"en": "⚠️ Your input matched multiple sessions; the first one was selected. If this is not the session you wanted, please use the full session ID.",
	},
	"msg_last_switched": {
		"zh": "已切换到最近会话 **%s** (`%s`)\n状态: %s",
		"en": "Switched to last active session **%s** (`%s`)\nStatus: %s",
	},
	"msg_last_footer": {
		"zh": "---\n\n💡 直接输入命令或消息即可继续交互",
		"en": "---\n\n💡 Type commands or messages to continue interacting",
	},
	"err_last_no_session": {
		"zh": "没有可用的活跃或空闲会话，请先使用 /new 创建会话",
		"en": "No active or idle sessions available. Use /new to create one first.",
	},
	"help_rename": {
		"zh": "• /rename [ID] <name> — 重命名会话（省略ID时默认当前活跃会话）",
		"en": "• /rename [ID] <name> — Rename a session (defaults to current active session)",
	},
	"msg_rename_usage": {
		"zh": "用法: /rename [会话ID] <新名称>（省略ID时重命名当前会话）",
		"en": "Usage: /rename [session-id] <new-name> (omit ID to rename current session)",
	},
	"err_rename_failed": {
		"zh": "重命名失败: %v\n\n尝试: `/list` 确认会话存在，名称不能与已有会话重复",
		"en": "Rename failed: %v\n\nTry: `/list` to verify the session exists; name must be unique",
	},
	"msg_renamed": {
		"zh": "会话 `%s` 已重命名为 **%s**",
		"en": "Session `%s` renamed to **%s**",
	},
	"msg_rename_footer": {
		"zh": "---\n\n💡 使用 /list 查看新名称，/session 查看完整详情",
		"en": "---\n\n💡 Use /list to see the new name, /session for full details",
	},
	"msg_active_marker": {
		"zh": " ★当前活跃",
		"en": " ★active",
	},
	"msg_list_footer": {
		"zh": "---\n\n💡 使用 `/attach <ID>` 接管会话，或使用 `/switch <ID>` 切换活跃会话",
		"en": "---\n\n💡 Use `/attach <ID>` to attach, or `/switch <ID>` to switch active session",
	},
	"err_permission_denied": {
		"zh": "权限不足: 您不是该项目的管理员。\n\n如需帮助，请联系项目管理员或使用 `/admin list` 查看管理员列表。",
		"en": "Permission denied: you are not an admin of this project.\n\nContact a project admin or use `/admin list` to see administrators.",
	},
	"help_dir": {
		"zh": "• /dir — 列出当前会话工作目录的文件",
		"en": "• /dir — List files in current session workspace",
	},
	"help_cd": {
		"zh": "• /cd [path] — 切换工作目录（省略时返回工作区根目录）",
		"en": "• /cd [path] — Change working directory (omits path to return to workspace root)",
	},
	"msg_dir_usage": {
		"zh": "用法: /dir",
		"en": "Usage: /dir",
	},
	"msg_cd_usage": {
		"zh": "用法: /cd [目录]（省略时回到工作区根目录）",
		"en": "Usage: /cd [directory] (omit to return to workspace root)",
	},
	"msg_dir_title": {
		"zh": "**工作目录内容**\n\n",
		"en": "**Workspace Files**\n\n",
	},
	"msg_dir_empty": {
		"zh": "工作目录为空",
		"en": "Workspace is empty",
	},
	"msg_dir_footer": {
		"zh": "---\n\n💡 使用 /cd [目录] 切换目录\n\n",
		"en": "---\n\n💡 Use /cd [directory] to change directory",
	},
	"msg_cd_sent": {
		"zh": "已发送 cd 命令: `%s`",
		"en": "cd command sent: `%s`",
	},
	"msg_cd_footer": {
		"zh": "---\n\n💡 使用 /dir 查看当前目录内容",
		"en": "---\n\n💡 Use /dir to see current directory contents",
	},
	"err_dir_failed": {
		"zh": "读取目录失败: %v\n\n尝试: `/cd <路径>` 切换工作目录",
		"en": "Failed to read directory: %v\n\nTry: `/cd <path>` to change working directory",
	},
	"err_cd_failed": {
		"zh": "发送 cd 命令失败: %v\n\n尝试: 检查路径是否存在，或使用 `/dir` 查看当前目录",
		"en": "Failed to send cd command: %v\n\nTry: check the path exists, or `/dir` for current directory",
	},
	"err_admin_required": {
		"zh": "权限不足: 需要管理员身份\n\n联系管理员获取权限，或使用 `/whoami` 查看当前身份",
		"en": "Permission denied: admin access required\n\nContact an admin, or `/whoami` to check your identity",
	},
	"err_admin_role": {
		"zh": "角色更新失败: %v\n\n尝试: 确认用户ID存在，且目标角色有效（admin/user）。",
		"en": "Failed to update role: %v\n\nTry: verify the user ID exists and the target role is valid (admin/user).",
	},
	"msg_admin_usage": {
		"zh": "用法: /admin promote <user_id> | demote <user_id>",
		"en": "Usage: /admin promote <user_id> | demote <user_id>",
	},
	"msg_admin_promoted": {
		"zh": "已提升用户 %s 为管理员",
		"en": "Promoted user %s to admin",
	},
	"msg_admin_demoted": {
		"zh": "已降级用户 %s 为普通用户",
		"en": "Demoted user %s to regular user",
	},
	"msg_admin_invalid_suggest": {
		"zh": "无效的管理子命令 `%s`。您是不是想输入 `%s`？\n\n可用子命令: list, promote, demote",
		"en": "Invalid admin subcommand `%s`. Did you mean `%s`?\n\nAvailable: list, promote, demote",
	},
	"help_aliases": {
		"zh": "快捷别名: /ls=/list, /rm=/delete, /del=/delete, /mv=/rename, /at=/attach, /kill=/stop, /c=/current, /h=/help, /n=/new, /s=/stop, /sw=/switch, /a=/attach, /q=/queue, /m=/memory, /p=/preview, /prv=/preview, /ex=/export, /rst=/restart, /r=/repeat, /bm=/bookmark, /bms=/bookmarks, /sc=/shortcuts, /st=/status, /v=/version, /me=/whoami, /his=/history, /sum=/summary, /src=/search, /tl=/timeline, /blk=/blocked, /ccl=/cancel, /clr=/clear",
		"en": "Aliases: /ls=/list, /rm=/delete, /del=/delete, /mv=/rename, /at=/attach, /kill=/stop, /c=/current, /h=/help, /n=/new, /s=/stop, /sw=/switch, /a=/attach, /q=/queue, /m=/memory, /p=/preview, /prv=/preview, /ex=/export, /rst=/restart, /r=/repeat, /bm=/bookmark, /bms=/bookmarks, /sc=/shortcuts, /st=/status, /v=/version, /me=/whoami, /his=/history, /sum=/summary, /src=/search, /tl=/timeline, /blk=/blocked, /ccl=/cancel, /clr=/clear",
	},
	"help_shortcuts": {
		"zh": "• /shortcuts — 显示所有快捷别名列表（/sc）",
		"en": "• /shortcuts — Show all command shortcuts (/sc)",
	},
	"msg_shortcuts_title": {
		"zh": "快捷别名列表",
		"en": "Command Shortcuts",
	},
	"msg_shortcuts_tip": {
		"zh": "---\n\n💡 输入 `/help <指令>` 可查看每个指令的详细用法和专属别名",
		"en": "---\n\n💡 Use `/help <command>` to see detailed usage and aliases for a specific command",
	},
	"help_category_session": {
		"zh": "**会话管理**",
		"en": "**Session Management**",
	},
	"help_category_info": {
		"zh": "**信息查询**",
		"en": "**Information**",
	},
	"help_category_system": {
		"zh": "**系统管理**",
		"en": "**System**",
	},
	"help_admin": {
		"zh": "• /admin list | promote <user_id> | demote <user_id> — 用户角色管理",
		"en": "• /admin list | promote <user_id> | demote <user_id> — User role management",
	},
	"help_lang": {
		"zh": "• /lang [zh|en] — 切换界面语言",
		"en": "• /lang [zh|en] — Switch interface language",
	},
	"msg_current_lang": {
		"zh": "当前语言: **%s**。用法: /lang zh 或 /lang en",
		"en": "Current language: **%s**. Usage: /lang zh or /lang en",
	},
	"err_invalid_lang": {
		"zh": "不支持的语言 `%s`。可选: zh / en\n\n尝试: `/lang zh` 或 `/lang en` 切换语言。",
		"en": "Unsupported language `%s`. Options: zh / en",
	},
	"err_invalid_lang_suggest": {
		"zh": "不支持的语言 `%s`。您是不是想输入 `%s`？\n\n用法: `/lang zh` 或 `/lang en`",
		"en": "Unsupported language `%s`. Did you mean `%s`?\n\nUsage: `/lang zh` or `/lang en`",
	},
	"msg_lang_set": {
		"zh": "语言已切换为 **%s**",
		"en": "Language switched to **%s**",
	},
	"help_approve": {
		"zh": "• /approve [session-id] | all — 批准最近的待处理审批请求（all = 批量批准全部）",
		"en": "• /approve [session-id] | all — Approve the most recent pending approval (all = bulk approve)",
	},
	"help_reject": {
		"zh": "• /reject [session-id] [reason] | all [reason] — 拒绝最近的待处理审批请求（all = 批量拒绝全部）",
		"en": "• /reject [session-id] [reason] | all [reason] — Reject the most recent pending approval (all = bulk reject)",
	},
	"msg_no_pending_approval": {
		"zh": "没有待处理的审批请求。\n\n💡 使用 `/approvals` 查看所有审批记录，或使用 `/approvals --all` 查看历史审批。",
		"en": "No pending approval requests.\n\n💡 Use `/approvals` to review all pending, or `/approvals --all` to see history.",
	},
	"msg_approved": {
		"zh": "已批准",
		"en": "Approved",
	},
	"msg_rejected": {
		"zh": "已拒绝",
		"en": "Rejected",
	},
	"err_resolve_approval": {
		"zh": "%s 审批失败: %v\n\n尝试: `/approvals` 查看审批状态，确认会话仍在等待中。",
		"en": "%s approval failed: %v\n\nTry: `/approvals` to check status, or verify the session is still pending.",
	},
	"msg_approval_resolved": {
		"zh": "%s %s 会话 `%s` 的审批请求:\n`%s`\n操作者: %s",
		"en": "%s %s approval for session `%s`:\n`%s`\nBy: %s",
	},
	"help_doctor": {
		"zh": "• /doctor — 运行系统健康诊断",
		"en": "• /doctor — Run system health diagnostics",
	},
	"msg_doctor_title": {
		"zh": "系统诊断结果",
		"en": "System Diagnostics",
	},
	"msg_doctor_all_ok": {
		"zh": "所有检查通过，系统状态良好。",
		"en": "All checks passed. The system looks healthy.",
	},
	"msg_doctor_footer": {
		"zh": "✅ %d/%d 项检查通过",
		"en": "✅ %d/%d checks passed",
	},
	"msg_output_truncated": {
		"zh": "\n... (输出已截断)",
		"en": "\n... (output truncated)",
	},
	"err_doctor_disabled": {
		"zh": "诊断功能未启用。\n\n在配置中设置 `enable_doctor = true` 后重试",
		"en": "Diagnostics are not enabled.\n\nSet `enable_doctor = true` in config and retry",
	},
	"msg_doctor_agent_binary": {
		"zh": "Agent 可执行文件",
		"en": "Agent Binary",
	},
	"msg_doctor_workspace": {
		"zh": "工作目录",
		"en": "Workspace Directory",
	},
	"msg_doctor_log_dir": {
		"zh": "日志目录",
		"en": "Log Directory",
	},
	"msg_doctor_database": {
		"zh": "数据库",
		"en": "Database",
	},
	"msg_doctor_agent_ok": {
		"zh": "所有 Agent 已在 PATH 中找到",
		"en": "all agents found in PATH",
	},
	"msg_doctor_agent_missing": {
		"zh": "缺失: %s",
		"en": "missing: %s",
	},
	"msg_doctor_workspace_not_configured": {
		"zh": "工作目录未配置",
		"en": "workspace dir not configured",
	},
	"msg_doctor_workspace_cannot_create": {
		"zh": "无法创建: %s",
		"en": "cannot create: %s",
	},
	"msg_doctor_workspace_not_dir": {
		"zh": "不是目录",
		"en": "not a directory",
	},
	"msg_doctor_log_default": {
		"zh": "使用默认值",
		"en": "using default",
	},
	"msg_doctor_db_memory": {
		"zh": "内存模式",
		"en": "memory mode",
	},
	"msg_doctor_db_cannot_create": {
		"zh": "无法创建目录: %s",
		"en": "cannot create dir: %s",
	},
	"lang_name": {
		"zh": "中文",
		"en": "English",
	},
	"help_provider": {
		"zh": "• /provider [type] — 查看或切换当前会话的 Agent Provider（省略时显示当前值）",
		"en": "• /provider [type] — View or switch current session agent provider (shows current value if omitted)",
	},
	"msg_provider_usage": {
		"zh": "用法: /provider list 或 /provider [claude|gemini|shell]（省略时显示当前值）",
		"en": "Usage: /provider list or /provider [claude|gemini|shell] (shows current value if omitted)",
	},
	"msg_provider_list": {
		"zh": "可用 Provider: %v",
		"en": "Available providers: %v",
	},
	"msg_provider_invalid_suggest": {
		"zh": "无效的 provider `%s`。您是不是想输入 `%s`？\n\n可用: %s",
		"en": "Invalid provider `%s`. Did you mean `%s`?\n\nAvailable: %s",
	},
	"msg_provider_invalid": {
		"zh": "无效的 provider `%s`。\n\n可用: %s",
		"en": "Invalid provider `%s`.\n\nAvailable: %s",
	},
	"err_provider_switch": {
		"zh": "切换 Provider 失败: %v\n\n尝试: `/provider list` 查看可用类型。",
		"en": "Failed to switch provider: %v\n\nTry: `/provider list` to see available types.",
	},
	"msg_provider_switched": {
		"zh": "已切换 Provider 为 **%s**，会话 `%s` 已重启",
		"en": "Provider switched to **%s**, session `%s` restarted",
	},
	"help_model": {
		"zh": "• /model [model] — 查看或切换当前会话的 Agent 模型（省略时显示当前值）",
		"en": "• /model [model] — View or switch current session agent model (shows current value if omitted)",
	},
	"msg_model_usage": {
		"zh": "用法: /model [model-name] — 省略时显示当前值",
		"en": "Usage: /model [model-name] — shows current value if omitted",
	},
	"msg_current_model": {
		"zh": "当前模型: **%s**（会话 `%s`）",
		"en": "Current model: **%s** (session `%s`)",
	},
	"msg_current_provider": {
		"zh": "当前 Provider: **%s**（会话 `%s`）",
		"en": "Current provider: **%s** (session `%s`)",
	},
	"err_model_switch": {
		"zh": "切换模型失败: %v\n\n尝试: `/provider list` 查看支持的模型。",
		"en": "Failed to switch model: %v\n\nTry: `/provider list` to see supported models.",
	},
	"msg_model_switched": {
		"zh": "已切换模型为 **%s**，会话 `%s` 已重启",
		"en": "Model switched to **%s**, session `%s` restarted",
	},
	"help_mode": {
		"zh": "• /mode [default|yolo|edit|plan|auto|dontask] — 查看或切换 Agent 权限模式（省略时显示当前值）",
		"en": "• /mode [default|yolo|edit|plan|auto|dontask] — View or switch agent permission mode (shows current value if omitted)",
	},
	"help_cleanup": {
		"zh": "• /cleanup [ID|name] — 清理已停止的会话（支持前缀ID或名称子串匹配；不带参数清理所有已停止会话）",
		"en": "• /cleanup [ID|name] — Clean up stopped sessions (prefix ID or name substring; no args = all stopped)",
	},
	"msg_cleanup_none": {
		"zh": "没有已停止的会话需要清理",
		"en": "No stopped sessions to clean up",
	},
	"msg_cleanup_done": {
		"zh": "已清理 %d 个会话",
		"en": "Cleaned up %d sessions",
	},
	"msg_cleanup_partial": {
		"zh": "已清理 %d/%d 个会话，部分失败: %s",
		"en": "Cleaned up %d/%d sessions, some failed: %s",
	},
	"msg_cleanup_skipped_protected": {
		"zh": "（已跳过 %d 个受保护会话）",
		"en": "(%d protected sessions skipped)",
	},
	"msg_cleanup_footer": {
		"zh": "---\n\n💡 使用 /list 查看剩余会话",
		"en": "---\n\n💡 Use /list to see remaining sessions",
	},
	"msg_cleanup_not_stopped": {
		"zh": "会话 `%s` **%s** 仍在运行中，无法通过 `/cleanup` 清理。请先使用 `/stop %s` 停止会话。",
		"en": "Session `%s` **%s** is still active and cannot be cleaned up. Use `/stop %s` first.",
	},
	"help_delete": {
		"zh": "• /delete [ID|name] — 删除会话并清理工作区（支持名称），省略时默认当前活跃会话",
		"en": "• /delete [ID|name] — Delete session and clean up workspace (supports name); defaults to current active session",
	},
	"help_restart": {
		"zh": "• /restart [ID] — 重启会话（默认当前活跃会话）",
		"en": "• /restart [ID] — Restart session (default: current active)",
	},
	"help_clear": {
		"zh": "• /clear [ID|all] — 清空会话的待处理命令队列，省略时自动选择活跃会话，`all` 清空所有队列",
		"en": "• /clear [ID|all] — Clear pending command queue; auto-selects active session if omitted, `all` clears all queues",
	},
	"help_queue": {
		"zh": "• /queue [ID] [--full] — 查看会话的待处理命令队列（--full 显示完整内容）；/queue remove <n> [ID] 移除指定项",
		"en": "• /queue [ID] [--full] — Show pending command queue (--full shows complete content); /queue remove <n> [ID] removes an item",
	},
	"msg_queue_usage": {
		"zh": "用法: /queue [session-id] — 查看指定会话的命令队列",
		"en": "Usage: /queue [session-id] — Show command queue for a session",
	},
	"msg_queue_title": {
		"zh": "**待处理命令队列** (%d/%d)",
		"en": "**Pending Command Queue** (%d/%d)",
	},
	"msg_queue_empty": {
		"zh": "当前队列为空（容量: %d/%d）。直接发送消息即可入队。",
		"en": "Queue is empty (capacity: %d/%d). Send a message directly to enqueue a command.",
	},
	"err_queue_failed": {
		"zh": "获取队列失败: %v\n\n尝试: `/status` 检查服务状态。",
		"en": "Failed to get queue: %v\n\nTry: `/status` to check service health.",
	},
	"msg_queue_remove_usage": {
		"zh": "用法: /queue remove <n> [session-id] — 移除队列第 n 个命令",
		"en": "Usage: /queue remove <n> [session-id] — Remove the nth queued command",
	},
	"err_queue_remove_invalid": {
		"zh": "无效的索引，请提供正整数\n\n用法: `/queue remove <序号>`，先使用 `/queue` 查看序号。",
		"en": "Invalid index; please provide a positive number\n\nUsage: `/queue remove <index>`. Use `/queue` first to see indices.",
	},
	"err_queue_remove_failed": {
		"zh": "移除队列项失败: %v\n\n尝试: 使用 `/queue` 查看有效序号。",
		"en": "Failed to remove queue item: %v\n\nTry: use `/queue` to see valid indices.",
	},
	"msg_queue_removed": {
		"zh": "已移除队列第 %d 项: `%s` (%s)",
		"en": "Removed queue item %d: `%s` (%s)",
	},
	"msg_clear_usage": {
		"zh": "用法: /clear [session-id|all] — 清空指定会话的命令队列，`all` 清空所有会话的队列",
		"en": "Usage: /clear [session-id|all] — Clear command queue for a session, `all` clears all session queues",
	},
	"err_clear_failed": {
		"zh": "清空队列失败: %v\n\n尝试: `/queue` 查看队列状态，或稍后再试。",
		"en": "Failed to clear queue: %v\n\nTry: `/queue` to check status, or retry later.",
	},
	"msg_cleared": {
		"zh": "已清空 %d 条待处理命令（会话 `%s`）",
		"en": "Cleared %d pending commands (session `%s`)",
	},
	"msg_clear_footer": {
		"zh": "---\n\n💡 使用 /queue 确认队列已清空",
		"en": "---\n\n💡 Use /queue to verify the queue is empty",
	},
	"help_cancel": {
		"zh": "• /cancel [ID|all] — 中断当前命令（发送 Ctrl+C），省略时自动选择活跃会话，`all` 取消所有运行中会话",
		"en": "• /cancel [ID|all] — Interrupt current command (Ctrl+C); auto-selects active session if omitted, `all` cancels all running",
	},
	"help_ps": {
		"zh": "• /ps <message> — 向当前会话发送消息",
		"en": "• /ps <message> — Send a message to the current session",
	},
	"help_whoami": {
		"zh": "• /whoami — 查看当前用户 ID",
		"en": "• /whoami — Show current user ID",
	},
	"help_version": {
		"zh": "• /version — 查看系统版本和构建信息",
		"en": "• /version — Show system version and build info",
	},
	"help_welcome": {
		"zh": "• /welcome — 快速上手指南",
		"en": "• /welcome — Quick-start guide for new users",
	},
	"msg_welcome_title": {
		"zh": "欢迎使用 Limi Connect",
		"en": "Welcome to Limi Connect",
	},
	"msg_welcome_desc": {
		"zh": "Limi Connect 是一个多智能体会话管理平台，通过 IM 消息直接控制 AI Agent 和终端会话。",
		"en": "Limi Connect is a multi-agent session management platform; control AI Agents and terminals via IM messages.",
	},
	"msg_welcome_quick_start": {
		"zh": "**快速开始**",
		"en": "**Quick Start**",
	},
	"msg_welcome_new": {
		"zh": "• `/new` — 创建一个会自动命名的会话",
		"en": "• `/new` — Create a session with an auto-generated name",
	},
	"msg_welcome_list": {
		"zh": "• `/list` — 查看所有会话状态",
		"en": "• `/list` — View all sessions and their status",
	},
	"msg_welcome_switch": {
		"zh": "• `/switch <名称>` — 切换到指定会话",
		"en": "• `/switch <name>` — Switch to the named session",
	},
	"msg_welcome_stop": {
		"zh": "• `/stop` — 停止当前会话",
		"en": "• `/stop` — Stop the current session",
	},
	"msg_welcome_attach": {
		"zh": "• `/attach` — 接管会话（获取实时输出流）",
		"en": "• `/attach` — Attach to a session for live output streaming",
	},
	"msg_welcome_tips": {
		"zh": "**提示**: 大多数命令支持会话名称匹配（无需记住ID）。输入 `/hint` 获取智能建议，`/help <命令>` 查看单个命令用法。",
		"en": "**Tip**: Most commands support session name matching (no need to remember IDs). Type `/hint` for smart suggestions, `/help <command>` for focused usage.",
	},
	"msg_welcome_help": {
		"zh": "需要更多帮助? 试试 `/help`、`/stats` 或 `/find <关键词>`。",
		"en": "Need more help? Try `/help`, `/stats`, or `/find <keyword>`.",
	},
	"msg_welcome_footer": {
		"zh": "---\n\n💡 使用 /shortcuts 查看所有命令别名，减少输入",
		"en": "---\n\n💡 Use /shortcuts to see all command aliases and type less",
	},
	"msg_welcome_active_sessions": {
		"zh": "您当前有 %d 个活跃会话：%s",
		"en": "You have %d active session(s): %s",
	},
	"msg_welcome_and_more": {
		"zh": " 及另外 %d 个",
		"en": " and %d more",
	},
	"msg_welcome_waiting_approval": {
		"zh": "您有 %d 个待处理的审批请求 — 使用 /approvals 查看。",
		"en": "You have %d pending approval(s) — use /approvals to review.",
	},
	"msg_version": {
		"zh": "**Limi Connect**\n版本: `%s`\nCommit: `%s`\n构建时间: %s",
		"en": "**Limi Connect**\nVersion: `%s`\nCommit: `%s`\nBuilt: %s",
	},
	"help_protect": {
		"zh": "• /protect [ID|all] — 标记会话为受保护（不会被自动停止），省略时自动选择活跃会话",
		"en": "• /protect [ID|all] — Mark session as protected; auto-selects active session if omitted",
	},
	"help_unprotect": {
		"zh": "• /unprotect [ID|all] — 取消会话保护标记，省略时自动选择活跃会话",
		"en": "• /unprotect [ID|all] — Remove protection; auto-selects active session if omitted",
	},
	"msg_protect_usage": {
		"zh": "用法: /protect [session-id|all] — 未提供 ID 时保护当前活跃会话，`all` 保护所有活跃会话",
		"en": "Usage: /protect [session-id|all] — Protects active session if no ID given, `all` protects all active sessions",
	},
	"msg_unprotect_usage": {
		"zh": "用法: /unprotect [session-id|all] — 未提供 ID 时取消当前活跃会话保护，`all` 取消所有会话保护",
		"en": "Usage: /unprotect [session-id|all] — Unprotects active session if no ID given, `all` unprotects all sessions",
	},
	"msg_protected": {
		"zh": "会话 `%s` 已受保护（不会被自动停止）",
		"en": "Session `%s` is now protected (survives idle auto-stop)",
	},
	"msg_protect_footer": {
		"zh": "---\n\n💡 使用 /list 查看受保护会话",
		"en": "---\n\n💡 Use /list to see protected sessions",
	},
	"msg_unprotected": {
		"zh": "会话 `%s` 已取消保护",
		"en": "Session `%s` protection removed",
	},
	"msg_unprotect_footer": {
		"zh": "---\n\n💡 使用 /list 查看所有会话",
		"en": "---\n\n💡 Use /list to see all sessions",
	},
	"err_protect_failed": {
		"zh": "保护会话失败: %v\n\n尝试: `/list` 确认会话存在，或使用 `/session <ID>` 查看详情。",
		"en": "Failed to protect session: %v\n\nTry: `/list` to verify the session exists, or `/session <ID>` for details.",
	},
	"err_unprotect_failed": {
		"zh": "取消保护失败: %v\n\n尝试: `/list` 确认会话存在，或使用 `/session <ID>` 查看详情。",
		"en": "Failed to unprotect session: %v\n\nTry: `/list` to verify the session exists, or `/session <ID>` for details.",
	},
	"help_find": {
		"zh": "• /find <关键词> — 按名称/ID/状态/标签搜索会话",
		"en": "• /find <keyword> — Search sessions by name/ID/state/tag",
	},
	"msg_find_usage": {
		"zh": "用法: /find <关键词> 或 /find running|idle|stopped|interrupted|waitingapproval — 支持状态简写和 state: agent: name: tag: 过滤器",
		"en": "Usage: /find <keyword> or /find running|idle|stopped|interrupted|waitingapproval — supports state shorthand and state: agent: name: tag: filters",
	},
	"msg_find_title": {
		"zh": "**搜索** 找到 %d 个匹配 \"%s\" 的会话:",
		"en": "**Search** Found %d session(s) matching \"%s\":",
	},
	"msg_find_none": {
		"zh": "没有找到匹配 \"%s\" 的会话。\n\n尝试: `/list` 查看全部会话，`/new` 创建新会话，或 `/find <状态>` 按状态筛选。",
		"en": "No sessions found matching \"%s\".\n\nTry: `/list` to see all sessions, `/new` to create one, or `/find <state>` to filter by status.",
	},
	"msg_find_none_suggest": {
		"zh": "没有找到匹配 \"%s\" 的会话。您是不是想搜索状态 `%s`？\n\n可用状态: running, idle, stopped, interrupted, waitingapproval",
		"en": "No sessions found matching \"%s\". Did you mean state `%s`?\n\nAvailable: running, idle, stopped, interrupted, waitingapproval",
	},
	"msg_running_title": {
		"zh": "**运行中会话 (%d)**",
		"en": "**Running Sessions (%d)**",
	},
	"msg_running_empty": {
		"zh": "没有运行中或空闲的会话。\n\n尝试: `/restart` 恢复已停止的会话，或 `/new` 创建新会话。",
		"en": "No running or idle sessions.\n\nTry: `/restart` to resume stopped sessions, or `/new` to create one.",
	},
	"help_approvals": {
		"zh": "• /approvals [all] [--full] — 查看待处理审批请求（all=显示全部状态；--full 显示完整内容）",
		"en": "• /approvals [all] [--full] — View pending approval requests (all=show all statuses; --full shows complete content)",
	},
	"help_clone": {
		"zh": "• /clone [ID|name] [新名称] — 克隆会话配置（支持名称匹配；克隆后自动切换到新会话）",
		"en": "• /clone [ID|name] [new-name] — Clone session config (supports name matching; auto-switches to the new session)",
	},
	"help_running": {
		"zh": "• /running [--full] — 查看所有运行中的会话及其队列状态（--full 显示队列内容预览）",
		"en": "• /running [--full] — Show all running sessions with queue depth (--full shows queued command preview)",
	},
	"msg_queue_more": {
		"zh": "... （还有 %d 条）",
		"en": "... (%d more)",
	},
	"msg_clone_usage": {
		"zh": "用法: /clone [session-id|name] [新名称] — 支持名称匹配；克隆后自动切换到新会话",
		"en": "Usage: /clone [session-id|name] [new-name] — supports name matching; auto-switches to the new session",
	},
	"msg_cloned": {
		"zh": "会话 **%s** (`%s`) 已克隆，已设为当前活跃会话。\nAgent: %s",
		"en": "Session **%s** (`%s`) cloned and set as your active session.\nAgent: %s",
	},
	"err_clone_failed": {
		"zh": "克隆失败: %v\n\n尝试: `/list` 检查源会话是否存在。",
		"en": "Clone failed: %v\n\nTry: `/list` to verify the source session exists.",
	},
	"err_session_limit": {
		"zh": "会话数量已达上限（每用户最多 %d 个），请先使用 /cleanup 清理已停止的会话",
		"en": "Session limit reached (max %d per user). Use /cleanup to free up sessions.",
	},
	"msg_approvals_title": {
		"zh": "**审批请求 (%d)**",
		"en": "**Approval Requests (%d)**",
	},
	"msg_no_approvals": {
		"zh": "当前没有待处理的审批请求\n\n尝试: `/approvals all` 查看历史审批，或使用 `/queue` 查看命令队列。",
		"en": "No pending approval requests\n\nTry: `/approvals all` to see past approvals, or `/queue` to check the command queue.",
	},
	"msg_no_pending_approvals": {
		"zh": "没有待处理的审批请求（所有记录已审批或已拒绝）。使用 `/approvals all` 查看全部。",
		"en": "No pending approvals (all records are approved or rejected). Use `/approvals all` to view all.",
	},
	"err_approvals": {
		"zh": "获取审批列表失败: %v\n\n尝试: `/queue` 查看等待中的命令。",
		"en": "Failed to list approvals: %v\n\nTry: `/queue` to see pending commands.",
	},
	"msg_admin_list_title": {
		"zh": "**用户列表**",
		"en": "**User List**",
	},
	"msg_admin_no_users": {
		"zh": "当前没有注册用户",
		"en": "No registered users",
	},
	"err_admin_users": {
		"zh": "获取用户列表失败: %v\n\n尝试: `/doctor` 诊断系统状态。",
		"en": "Failed to list users: %v\n\nTry: `/doctor` to diagnose system health.",
	},
	"msg_raw_sent": {
		"zh": "已发送到会话 **%s** (`%s`)",
		"en": "Sent to session **%s** (`%s`)",
	},
	"msg_raw_queue": {
		"zh": "队列: %d/%d（命令正在排队中）",
		"en": "Queue: %d/%d (commands are queued)",
	},
	"help_ping": {
		"zh": "• /ping — 测试系统响应延迟",
		"en": "• /ping — Check system response latency",
	},
	"msg_ping": {
		"zh": "Pong! 延迟: %s",
		"en": "Pong! Latency: %s",
	},
	"msg_ping_footer": {
		"zh": "---\n\n💡 使用 /status 查看完整服务状态，/uptime 查看运行时长",
		"en": "---\n\n💡 Use /status for full service status, /uptime for runtime",
	},
	"help_uptime": {
		"zh": "• /uptime — 查看服务运行时间",
		"en": "• /uptime — Show service uptime",
	},
	"msg_uptime": {
		"zh": "服务已运行 **%s** (启动于 %s)",
		"en": "Service has been running for **%s** (started %s)",
	},
	"help_quota": {
		"zh": "• /quota — 查看会话配额使用情况",
		"en": "• /quota — Show session quota usage",
	},
	"help_hint": {
		"zh": "• /hint — 智能提示：根据当前会话状态给出下一步操作建议",
		"en": "• /hint — Smart hints: suggests next steps based on your current session state",
	},
	"msg_quota": {
		"zh": "会话配额: **%d/%d** (%s)",
		"en": "Session quota: **%d/%d** (%s)",
	},
	"msg_quota_unlimited": {
		"zh": "无限制",
		"en": "unlimited",
	},
	"help_time": {
		"zh": "• /time — 查看服务器当前时间",
		"en": "• /time — Show server current time",
	},
	"msg_time": {
		"zh": "服务器时间: **%s** (%s)",
		"en": "Server time: **%s** (%s)",
	},
	"help_config": {
		"zh": "• /config — 查看运行时配置",
		"en": "• /config — Show runtime configuration",
	},
	"help_top": {
		"zh": "• /top [n] [--name] — 查看最近活跃的 n 个会话（默认 5，最大 20），--name 按名称字母排序",
		"en": "• /top [n] [--name] — Show most recently active sessions (default 5, max 20), --name to sort alphabetically",
	},
	"help_today": {
		"zh": "• /today — 查看今天创建的会话",
		"en": "• /today — Show sessions created today",
	},
	"help_stale": {
		"zh": "• /stale [duration] [--full] [--stop-all] [--dry-run] — 显示超过指定时间未活动的会话（默认 30m；--full 显示详情；--dry-run 预览将被停止的会话；--stop-all 一键停止，跳过已保护会话）",
		"en": "• /stale [duration] [--full] [--stop-all] [--dry-run] — Show sessions idle longer than threshold (default 30m; --full shows details; --dry-run previews sessions to stop; --stop-all bulk stops, skipping protected ones)",
	},
	"help_compare": {
		"zh": "• /compare <id/name1> <id/name2> [--full] — 并排对比两个会话（--full 显示完整最后命令）",
		"en": "• /compare <id/name1> <id/name2> [--full] — Side-by-side session comparison (--full shows complete last command)",
	},
	"help_count": {
		"zh": "• /count [session-id/name] — 查看会话的命令/输出统计",
		"en": "• /count [session-id/name] — Show session command/output statistics",
	},
	"help_tag": {
		"zh": "• /tag add|remove|clear|list [tag] — 管理会话标签",
		"en": "• /tag add|remove|clear|list [tag] — Manage session tags",
	},
	"help_tags": {
		"zh": "• /tags — 显示当前会话的标签（别名: /tag list）",
		"en": "• /tags — Show current session tags (alias: /tag list)",
	},
	"help_stats": {
		"zh": "• /stats — 查看会话统计",
		"en": "• /stats — Show session statistics",
	},
	"msg_top_title": {
		"zh": "**最近活跃的会话 (%d)**",
		"en": "**Most Recently Active Sessions (%d)**",
	},
	"msg_top_title_name": {
		"zh": "**所有会话（按名称排序）**",
		"en": "**All Sessions (Alphabetical)**",
	},
	"msg_top_footer": {
		"zh": "---\n\n💡 使用 /list 查看完整列表，/running 查看运行中会话",
		"en": "---\n\n💡 Use /list for full list, /running for running sessions",
	},
	"err_top_invalid": {
		"zh": "无效的显示数量: `%s`\n\n用法: `/top [数字]`，显示最近活跃的 N 个会话（默认 5，最大 20）。示例: `/top 10`",
		"en": "Invalid limit: `%s`\n\nUsage: `/top [number]` to show N most recently active sessions (default 5, max 20). Example: `/top 10`",
	},
	"msg_today_title": {
		"zh": "**今日创建的会话 (%d)**",
		"en": "**Sessions Created Today (%d)**",
	},
	"msg_today_footer": {
		"zh": "---\n\n💡 共 %d 个会话 · 使用 /summary 查看详情",
		"en": "---\n\n💡 %d session(s) · use /summary for details",
	},
	"msg_compare_title": {
		"zh": "**会话对比**",
		"en": "**Session Comparison**",
	},
	"msg_compare_usage": {
		"zh": "用法: /compare <session-1> [session-2] — 提供单个会话时自动与活跃会话对比",
		"en": "Usage: /compare <session-1> [session-2] — Provide one session to compare against the active session",
	},
	"msg_compare_footer": {
		"zh": "---\n\n💡 使用 /diff 查看命令历史差异\n\n",
		"en": "---\n\n💡 Use /diff to compare command history",
	},
	"msg_compare_state": {
		"zh": "状态",
		"en": "State",
	},
	"msg_compare_mode": {
		"zh": "模式",
		"en": "Mode",
	},
	"msg_compare_agent": {
		"zh": "Agent",
		"en": "Agent",
	},
	"msg_compare_age": {
		"zh": "运行时长",
		"en": "Age",
	},
	"msg_compare_idle": {
		"zh": "空闲",
		"en": "Idle",
	},
	"msg_compare_last_cmd": {
		"zh": "最后命令",
		"en": "Last CMD",
	},
	"msg_count_usage": {
		"zh": "用法: /count [session-id/name]，不指定参数则查看当前活跃会话",
		"en": "Usage: /count [session-id/name]; omit arg for the active session",
	},
	"msg_count_result": {
		"zh": "会话 **%s** (`%s`) 统计:\n- 命令数: %d\n- 输出数: %d\n- 总字符数: %d\n- 存储大小: %s\n- 平均输出长度: %d",
		"en": "Session **%s** (`%s`) stats:\n- Commands: %d\n- Outputs: %d\n- Total chars: %d\n- Storage: %s\n- Avg output: %d",
	},
	"help_diff": {
		"zh": "• /diff <id/name1> <id/name2> — 对比两个会话的命令历史差异",
		"en": "• /diff <id/name1> <id/name2> — Compare command history between two sessions",
	},
	"msg_diff_title": {
		"zh": "命令历史对比: **%s** vs **%s**",
		"en": "Command diff: **%s** vs **%s**",
	},
	"msg_diff_usage": {
		"zh": "用法: /diff <session-1> [session-2] — 提供单个会话时自动与活跃会话对比",
		"en": "Usage: /diff <session-1> [session-2] — Provide one session to diff against the active session",
	},
	"msg_diff_shared": {
		"zh": "共有命令 (%d):",
		"en": "Shared commands (%d):",
	},
	"msg_diff_only": {
		"zh": "**%s** 独有命令 (%d):",
		"en": "Only in **%s** (%d):",
	},
	"msg_diff_empty": {
		"zh": "两个会话均无命令历史。",
		"en": "Both sessions have no command history.",
	},
	"msg_diff_footer": {
		"zh": "---\n\n💡 使用 /compare 查看会话概览对比\n\n",
		"en": "---\n\n💡 Use /compare for session overview comparison",
	},
	"help_broadcast": {
		"zh": "• /broadcast [--quiet|-q] <命令> — 向所有运行中/空闲的会话广播命令（--quiet 仅显示成功/失败计数）",
		"en": "• /broadcast [--quiet|-q] <command> — Broadcast to all running/idle sessions (--quiet shows counts only)",
	},
	"help_sendto": {
		"zh": "• /sendto [ID/name] <命令> — 向指定会话发送命令（不切换当前会话），省略会话时发送到当前活跃会话",
		"en": "• /sendto [ID/name] <command> — Send a command without switching; omits session to send to the active one",
	},
	"msg_broadcast_usage": {
		"zh": "用法: /broadcast <命令>",
		"en": "Usage: /broadcast <command>",
	},
	"msg_broadcast_sent": {
		"zh": "已广播命令 `%s` 到 **%d** 个会话:",
		"en": "Broadcasted `%s` to **%d** sessions:",
	},
	"msg_broadcast_failed": {
		"zh": "❌ **%d** 个会话发送失败",
		"en": "❌ Failed to send to **%d** sessions",
	},
	"msg_broadcast_ok": {
		"zh": "✅ 成功: %d | ❌ 失败: %d",
		"en": "✅ Succeeded: %d | ❌ Failed: %d",
	},
	"msg_broadcast_footer": {
		"zh": "---\n\n💡 使用 /running 查看命令执行状态，/dashboard 查看会话概览",
		"en": "---\n\n💡 Use /running to check command status, /dashboard for session overview",
	},
	"msg_broadcast_no_targets": {
		"zh": "没有可广播的会话。\n\n您当前的会话都不是运行中或空闲状态。\n尝试: `/restart` 恢复已停止的会话，或 `/new` 创建新会话后再广播。",
		"en": "No sessions available to broadcast to.\n\nNone of your sessions are currently running or idle.\nTry: `/restart` to resume stopped sessions, or `/new` to create one and then broadcast.",
	},
	"msg_tag_usage": {
		"zh": "用法: /tag add <tag> | remove <tag> | clear | list",
		"en": "Usage: /tag add <tag> | remove <tag> | clear | list",
	},
	"msg_tag_invalid_suggest": {
		"zh": "无效的 tag 子命令 `%s`。您是不是想输入 `%s`？\n\n可用: add, remove, clear, list",
		"en": "Invalid tag subcommand `%s`. Did you mean `%s`?\n\nAvailable: add, remove, clear, list",
	},
	"msg_tag_add_usage": {
		"zh": "用法: /tag add <tag>",
		"en": "Usage: /tag add <tag>",
	},
	"msg_tag_remove_usage": {
		"zh": "用法: /tag remove <tag>",
		"en": "Usage: /tag remove <tag>",
	},
	"msg_tag_added": {
		"zh": "已添加标签 `%s`。",
		"en": "Tag `%s` added.",
	},
	"msg_tag_exists": {
		"zh": "标签 `%s` 已存在。",
		"en": "Tag `%s` already exists.",
	},
	"msg_tag_removed": {
		"zh": "已移除标签 `%s`。",
		"en": "Tag `%s` removed.",
	},
	"msg_tag_not_found": {
		"zh": "未找到标签 `%s`。",
		"en": "Tag `%s` not found.",
	},
	"msg_tag_cleared": {
		"zh": "已清除所有标签。",
		"en": "All tags cleared.",
	},
	"msg_tag_footer": {
		"zh": "---\n\n💡 使用 /tag list 查看标签，/find 按标签搜索",
		"en": "---\n\n💡 Use /tag list to review tags, /find to search by tag",
	},
	"msg_no_tags": {
		"zh": "当前会话没有标签。\n\n使用方法: `/tag add <名称>` 添加标签",
		"en": "No tags on this session.\n\nUsage: `/tag add <name>` to add a tag",
	},
	"msg_tags_title": {
		"zh": "标签 (%d): %s",
		"en": "Tags (%d): %s",
	},
	"msg_no_today_sessions": {
		"zh": "今天还没有创建任何会话。\n\n尝试: `/new` 创建会话，或 `/list` 查看现有会话。",
		"en": "No sessions created today.\n\nTry: `/new` to create one, or `/list` to see existing sessions.",
	},
	"msg_stats_title": {
		"zh": "**会话统计**",
		"en": "**Session Statistics**",
	},
	"msg_stats_total": {
		"zh": "• 总会话数: %d",
		"en": "• Total sessions: %d",
	},
	"msg_stats_running": {
		"zh": "• 运行中: %d",
		"en": "• Running: %d",
	},
	"msg_stats_idle": {
		"zh": "• 空闲: %d",
		"en": "• Idle: %d",
	},
	"msg_stats_active": {
		"zh": "• 活跃总数: %d",
		"en": "• Active total: %d",
	},
	"msg_stats_stopped": {
		"zh": "• 已停止: %d",
		"en": "• Stopped: %d",
	},
	"msg_stats_interrupted": {
		"zh": "• 已中断: %d",
		"en": "• Interrupted: %d",
	},
	"msg_stats_waiting": {
		"zh": "• 等待审批: %d",
		"en": "• Waiting approval: %d",
	},
	"msg_stats_oldest": {
		"zh": "• 最早会话: %s 前",
		"en": "• Oldest session: %s ago",
	},
	"msg_stats_newest": {
		"zh": "• 最新会话: %s 前",
		"en": "• Newest session: %s ago",
	},
	"msg_stats_total_cmd": {
		"zh": "• 总命令数: %d",
		"en": "• Total commands: %d",
	},
	"msg_stats_total_out": {
		"zh": "• 总输出数: %d",
		"en": "• Total outputs: %d",
	},
	"msg_stats_total_storage": {
		"zh": "• 总存储: %s",
		"en": "• Total storage: %s",
	},
	"help_summary": {
		"zh": "• /summary [ID] — 查看会话活动摘要",
		"en": "• /summary [ID] — Show session activity summary",
	},
	"msg_summary_usage": {
		"zh": "用法: /summary [会话ID或名称]",
		"en": "Usage: /summary [session ID or name]",
	},
	"msg_summary_title": {
		"zh": "摘要: %s (`%s`)",
		"en": "Summary: %s (`%s`)",
	},
	"msg_summary_state": {
		"zh": "• 状态: `%s`",
		"en": "• State: `%s`",
	},
	"msg_summary_duration": {
		"zh": "• 持续时间: %s",
		"en": "• Duration: %s",
	},
	"msg_summary_commands": {
		"zh": "• 命令数: %d",
		"en": "• Commands: %d",
	},
	"msg_summary_outputs": {
		"zh": "• 输出行数: %d",
		"en": "• Outputs: %d",
	},
	"msg_summary_last_activity": {
		"zh": "• 最后活动: %s",
		"en": "• Last activity: %s",
	},
	"msg_summary_protected": {
		"zh": "• 📌 已保护",
		"en": "• 📌 Protected",
	},
	"msg_ago": {
		"zh": "前",
		"en": "ago",
	},
	"msg_idle": {
		"zh": "空闲",
		"en": "idle",
	},
	"msg_queue_abbr": {
		"zh": "队列",
		"en": "queue",
	},
	"msg_min": {
		"zh": "分钟",
		"en": "min",
	},
	"msg_days": {
		"zh": "天",
		"en": "days",
	},
	"msg_default": {
		"zh": "默认",
		"en": "default",
	},
	"help_search": {
		"zh": "• /search <关键词> [范围] [--full] — 搜索历史输出（支持会话名、--all、数量；--full 显示完整内容）",
		"en": "• /search <keyword> [scope] [--full] — Search output (session name, --all, or limit; --full shows complete content)",
	},
	"msg_search_usage": {
		"zh": "用法: /search <关键词> [session-id/name | --all | limit] [limit]",
		"en": "Usage: /search <keyword> [session-id/name | --all | limit] [limit]",
	},
	"msg_search_results": {
		"zh": "找到 %d 条包含 `%s` 的结果:",
		"en": "Found %d matches for `%s`:",
	},
	"msg_search_all_results": {
		"zh": "在所有会话中找到 %d 条包含 `%s` 的结果:",
		"en": "Found %d matches for `%s` across all sessions:",
	},
	"msg_no_search_results": {
		"zh": "在历史输出中未找到 `%s`。\n\n尝试: `/search --all` 搜索所有会话，或 `/history 20` 浏览更多输出。",
		"en": "No matches found for `%s` in output history.\n\nTry: `/search --all` to search across all sessions, or `/history 20` to browse more output.",
	},
	"msg_search_scanned": {
		"zh": "扫描了 %d 条输出 · 匹配 %d 条",
		"en": "---\n\nScanned %d outputs · %d matches",
	},
	"msg_search_scanned_all": {
		"zh": "扫描了 %d 个会话的 %d 条输出 · 匹配 %d 条",
		"en": "---\n\nScanned %d sessions, %d outputs · %d matches",
	},
	"help_bookmark": {
		"zh": "• /bookmark [备注] — 为最近输出添加书签（别名: /bm）；/bookmark clear 清除",
		"en": "• /bookmark [note] — Bookmark the latest output (alias: /bm); /bookmark clear to reset",
	},
	"help_bookmarks": {
		"zh": "• /bookmarks [--full] — 列出当前会话所有书签（别名: /bms）；--full 显示完整内容",
		"en": "• /bookmarks [--full] — List bookmarks for current session (alias: /bms); --full shows complete content",
	},
	"msg_bookmarked": {
		"zh": "已添加书签（共 %d 条）。",
		"en": "Bookmarked (total %d).",
	},
	"msg_bookmark_save_footer": {
		"zh": "---\n\n💡 使用 /bookmarks 查看已保存的书签",
		"en": "---\n\n💡 Use /bookmarks to see saved bookmarks",
	},
	"msg_bookmarks_cleared": {
		"zh": "已清除当前会话的所有书签。",
		"en": "Bookmarks cleared for current session.",
	},
	"msg_no_bookmarks": {
		"zh": "当前会话没有书签。\n\n使用方法: 查看输出后输入 `/bookmark [备注]` 即可保存。",
		"en": "No bookmarks in this session.\n\nUsage: after viewing output, type `/bookmark [note]` to save it.",
	},
	"msg_bookmarks_title": {
		"zh": "书签列表（共 %d 条）:",
		"en": "Bookmarks (%d):",
	},
	"msg_bookmarks_footer": {
		"zh": "---\n\n💡 提示: `/bookmark clear` 清除所有书签",
		"en": "---\n\n💡 Hint: `/bookmark clear` to remove all bookmarks",
	},
	"msg_config_title": {
		"zh": "**当前配置**",
		"en": "**Runtime Config**",
	},
	"msg_config_platform": {
		"zh": "平台",
		"en": "Platform",
	},
	"msg_config_workspace": {
		"zh": "工作目录",
		"en": "Workspace Dir",
	},
	"msg_config_idle_timeout": {
		"zh": "空闲超时",
		"en": "Idle Timeout",
	},
	"msg_config_max_sessions": {
		"zh": "每用户最大会话数",
		"en": "Max Sessions Per User",
	},
	"msg_config_queue_depth": {
		"zh": "队列深度",
		"en": "Queue Depth",
	},
	"msg_config_rate_limit": {
		"zh": "速率限制 (RPS/Burst)",
		"en": "Rate Limit (RPS/Burst)",
	},
	"msg_config_keep_days": {
		"zh": "输出保留天数",
		"en": "Output Keep Days",
	},
	"msg_config_default_project": {
		"zh": "默认项目",
		"en": "Default Project",
	},
	"msg_config_display_mode": {
		"zh": "显示模式",
		"en": "Display Mode",
	},
	"msg_config_attachment": {
		"zh": "自动发送附件",
		"en": "Auto Attachment",
	},
	"err_config_unavailable": {
		"zh": "配置暂不可用。\n\n尝试: 检查配置文件存在且格式正确，或使用 `/status` 查看系统状态",
		"en": "Configuration is currently unavailable.\n\nTry: check that the config file exists and is valid, or use `/status` to see system state",
	},
	"msg_disabled": {
		"zh": "已禁用",
		"en": "disabled",
	},
	"msg_unlimited": {
		"zh": "无限制",
		"en": "unlimited",
	},
	"help_repeat": {
		"zh": "• /repeat — 重复上一条命令（别名: /r）",
		"en": "• /repeat — Repeat the last command (alias: /r)",
	},
	"help_blocked": {
		"zh": "• /blocked [session-id/name] [--full] [--all] — 查看会话中被拦截的命令（--all 查看全部会话，--full 显示完整内容）",
		"en": "• /blocked [session-id/name] [--full] [--all] — Show blocked commands for a session (--all for all sessions, --full for complete content)",
	},
	"msg_blocked_title": {
		"zh": "被拦截的命令",
		"en": "Blocked Commands",
	},
	"msg_blocked_usage": {
		"zh": "用法: /blocked [session-id/name] [--full] [--all]，省略参数则查看当前会话，--all 查看全部会话",
		"en": "Usage: /blocked [session-id/name] [--full] [--all]; omit arg for the active session, --all for all sessions",
	},
	"msg_no_blocked": {
		"zh": "该会话没有被拦截的命令。\n\n尝试: `/blocked --all` 查看所有会话中的拦截记录",
		"en": "No blocked commands in this session.\n\nTry: `/blocked --all` to see blocked commands across all sessions",
	},
	"msg_blocked_badge": {
		"zh": " [已拦截]",
		"en": " [blocked]",
	},
	"msg_blocked_session": {
		"zh": "会话: **%s** (`%s`)",
		"en": "Session: **%s** (`%s`)",
	},
	"msg_blocked_footer": {
		"zh": "---\n\n共 %d 条被拦截的命令\n\n💡 使用 `/blocked --full` 查看完整命令和原因\n\n",
		"en": "---\n\n%d blocked command(s) total\n\n💡 Use `/blocked --full` to see full commands and reasons",
	},
	"msg_blocked_footer_all": {
		"zh": "---\n\n共 %d 个会话存在被拦截的命令\n\n💡 使用 `/blocked --full` 查看完整命令",
		"en": "---\n\n%d session(s) with blocked commands\n\n💡 Use `/blocked --full` for full commands",
	},
	"err_list_commands": {
		"zh": "获取命令历史失败: %v\n\n尝试: `/status` 检查会话状态。",
		"en": "Failed to list commands: %v\n\nTry: `/status` to check session health.",
	},
	"msg_repeated": {
		"zh": "已重复发送: `%s`",
		"en": "Repeated: `%s`",
	},
	"msg_repeat_footer": {
		"zh": "---\n\n💡 使用 /queue 查看发送队列，/history 查看历史",
		"en": "---\n\n💡 Use /queue to check the send queue, /history to review",
	},
	"err_repeat_failed": {
		"zh": "获取命令历史失败: %v\n\n尝试: `/history` 查看命令历史，或 `/status` 检查会话状态。",
		"en": "Failed to fetch command history: %v",
	},
	"msg_no_repeat": {
		"zh": "当前会话没有可重复的历史命令。\n\n尝试: 发送一条消息或命令来创建历史记录，或使用 `/history` 查看全部历史",
		"en": "No previous command to repeat in this session.\n\nTry: send a message or command to create history, or use `/history` to browse all records",
	},
	"msg_no_repeat_valid": {
		"zh": "当前会话没有可重复的有效命令（已过滤掉 /repeat、/redo 等控制命令）。\n\n尝试: 发送一条实际的消息或命令",
		"en": "No valid repeatable command in this session (meta commands like /repeat and /redo are skipped).\n\nTry: send an actual message or command",
	},
	"help_status": {
		"zh": "• /status — 查看系统状态",
		"en": "• /status — Show system status",
	},
	"help_forget": {
		"zh": "• /forget — 取消当前活跃会话关联（不停止/不删除）",
		"en": "• /forget — Clear active session association (does not stop or delete it)",
	},
	"msg_forgotten": {
		"zh": "已取消对会话 `%s` 的关联。",
		"en": "Unlinked from session `%s`.",
	},
	"msg_forget_footer": {
		"zh": "---\n\n💡 使用 /last 快速回到最近会话，/list 查看所有会话",
		"en": "---\n\n💡 Use /last to return to the most recent session, /list to see all",
	},
	"msg_mode_usage": {
		"zh": "用法: /mode [default|yolo|edit|plan|auto|dontask] — 省略时显示当前值",
		"en": "Usage: /mode [default|yolo|edit|plan|auto|dontask] — shows current value if omitted",
	},
	"msg_current_mode": {
		"zh": "当前权限模式: **%s**（会话 `%s`）",
		"en": "Current permission mode: **%s** (session `%s`)",
	},
	"msg_mode_invalid": {
		"zh": "无效的模式。可用模式: default, yolo, edit, plan, auto, dontask",
		"en": "Invalid mode. Available: default, yolo, edit, plan, auto, dontask",
	},
	"msg_mode_invalid_suggest": {
		"zh": "无效的模式 `%s`。您是不是想输入 `%s`？\n\n可用模式: default, yolo, edit, plan, auto, dontask",
		"en": "Invalid mode `%s`. Did you mean `%s`?\n\nAvailable: default, yolo, edit, plan, auto, dontask",
	},
	"err_mode_switch": {
		"zh": "切换模式失败: %v\n\n尝试: `/mode` 查看当前模式，确认模式名称正确。",
		"en": "Failed to switch mode: %v\n\nTry: `/mode` to see current mode, or verify the mode name.",
	},
	"msg_mode_switched": {
		"zh": "已切换权限模式为 **%s**（会话 `%s`）",
		"en": "Permission mode switched to **%s** (session `%s`)",
	},
	"msg_delete_usage": {
		"zh": "用法: /delete [session-id|name] — 省略参数时默认当前活跃会话，支持名称匹配",
		"en": "Usage: /delete [session-id|name] — defaults to active session, supports name matching",
	},
	"err_delete_failed": {
		"zh": "删除会话失败: %v\n\n尝试: `/list` 确认会话未被保护（保护中的会话需先 `/unprotect`）。",
		"en": "Failed to delete session: %v\n\nTry: `/list` to verify the session is not protected (use `/unprotect` first).",
	},
	"err_delete_protected": {
		"zh": "会话已受保护，请先取消保护后再删除。\n\n使用 `/unprotect <ID>` 取消保护。",
		"en": "Session is protected. Unprotect it first before deleting.\n\nUse `/unprotect <ID>` to remove protection.",
	},
	"msg_deleted": {
		"zh": "会话已删除",
		"en": "Session deleted",
	},
	"msg_delete_footer": {
		"zh": "---\n\n💡 使用 /list 查看剩余会话，或使用 /new 创建新会话",
		"en": "---\n\n💡 Use /list to see remaining sessions or /new to create one",
	},
	"msg_restart_usage": {
		"zh": "用法: /restart [session-id|all]，省略参数则重启当前或第一个已停止的会话，`all` 重启所有已停止的会话",
		"en": "Usage: /restart [session-id|all]; omit arg to restart the active or first stopped session, `all` restarts all stopped sessions",
	},
	"msg_no_stopped_sessions": {
		"zh": "没有已停止或中断的会话需要重启。\n\n当前所有会话都在运行中或空闲中。如需停止会话，使用 `/stop <会话名/ID>`。",
		"en": "No stopped or interrupted sessions to restart.\n\nAll sessions are currently running or idle. To stop a session, use `/stop <session-name/ID>`.",
	},
	"msg_restarted": {
		"zh": "会话 **%s** (`%s`) 已重启",
		"en": "Session **%s** (`%s`) restarted",
	},
	"msg_restart_footer": {
		"zh": "---\n\n💡 直接输入命令或消息即可开始交互",
		"en": "---\n\n💡 Type commands or messages to start interacting",
	},
	"msg_cancel_usage": {
		"zh": "用法: /cancel [session-id|all]，省略参数则取消当前会话，`all` 取消所有活跃会话",
		"en": "Usage: /cancel [session-id|all]; omit arg to cancel the active session, `all` cancels all active sessions",
	},
	"err_cancel_failed": {
		"zh": "取消失败: %v\n\n尝试: `/status` 检查会话状态，确认会话正在运行。",
		"en": "Cancel failed: %v",
	},
	"msg_cancelled": {
		"zh": "已发送中断信号到会话 `%s`",
		"en": "Interrupt signal sent to session `%s`",
	},
	"msg_cancel_footer": {
		"zh": "---\n\n💡 使用 /list 查看会话状态",
		"en": "---\n\n💡 Use /list to check session status",
	},
	"msg_ps_usage": {
		"zh": "用法: /ps <message> — 向当前会话发送消息",
		"en": "Usage: /ps <message> — Send a message to the current session",
	},
	"err_ps_failed": {
		"zh": "发送失败: %v\n\n尝试: `/status` 检查系统状态，或 `/queue` 查看队列。",
		"en": "Send failed: %v\n\nTry: `/status` for system health, or `/queue` to check the queue.",
	},
	"msg_ps_sent": {
		"zh": "已发送到会话 `%s`",
		"en": "Sent to session `%s`",
	},
	"msg_ps_footer": {
		"zh": "---\n\n💡 使用 /queue 查看发送队列",
		"en": "---\n\n💡 Use /queue to check the send queue",
	},
	"msg_whoami": {
		"zh": "当前用户 ID: `%s`",
		"en": "Current user ID: `%s`",
	},
	"msg_whoami_title": {
		"zh": "用户信息",
		"en": "User Profile",
	},
	"msg_whoami_id": {
		"zh": "• ID: `%s`",
		"en": "• ID: `%s`",
	},
	"msg_whoami_role": {
		"zh": "• 角色: **%s**",
		"en": "• Role: **%s**",
	},
	"msg_whoami_sessions": {
		"zh": "• 会话: %d 总计 (%d 活跃)",
		"en": "• Sessions: %d total (%d active)",
	},
	"msg_whoami_quota": {
		"zh": "• 配额: %s",
		"en": "• Quota: %s",
	},
	"msg_state_running": {
		"zh": "运行中",
		"en": "running",
	},
	"msg_state_idle": {
		"zh": "空闲",
		"en": "idle",
	},
	"msg_state_stopped": {
		"zh": "已停止",
		"en": "stopped",
	},
	"msg_state_interrupted": {
		"zh": "已中断",
		"en": "interrupted",
	},
	"msg_state_name_running": {
		"zh": "运行中",
		"en": "Running",
	},
	"msg_state_name_idle": {
		"zh": "空闲",
		"en": "Idle",
	},
	"msg_state_name_stopped": {
		"zh": "已停止",
		"en": "Stopped",
	},
	"msg_state_name_interrupted": {
		"zh": "已中断",
		"en": "Interrupted",
	},
	"msg_state_name_waiting_approval": {
		"zh": "等待审批",
		"en": "WaitingApproval",
	},
	"msg_status": {
		"zh": "**系统状态**\n- 会话: %d (%s)\n- 项目: %d\n- 版本: %s (%s)\n- 构建时间: %s\n- 运行时: %s/%s %s",
		"en": "**System Status**\n- Sessions: %d (%s)\n- Projects: %d\n- Version: %s (%s)\n- Built: %s\n- Runtime: %s/%s %s",
	},
	"help_memory": {
		"zh": "• /memory save <name> | load <name> | list | delete <name> — 会话记忆管理",
		"en": "• /memory save <name> | load <name> | list | delete <name> — Session memory management",
	},
	"msg_memory_usage": {
		"zh": "用法: /memory save <name> | load <name> | list | delete <name>",
		"en": "Usage: /memory save <name> | load <name> | list | delete <name>",
	},
	"msg_memory_invalid_suggest": {
		"zh": "无效的 memory 子命令 `%s`。您是不是想输入 `%s`？\n\n可用: save, load, list, delete",
		"en": "Invalid memory subcommand `%s`. Did you mean `%s`?\n\nAvailable: save, load, list, delete",
	},
	"msg_memory_saved": {
		"zh": "记忆 **%s** 已保存",
		"en": "Memory **%s** saved",
	},
	"msg_memory_save_footer": {
		"zh": "---\n\n💡 使用 /memory list 查看所有记忆，/memory load %s 恢复",
		"en": "---\n\n💡 Use /memory list to see all memories, /memory load %s to restore",
	},
	"msg_memory_loaded": {
		"zh": "记忆 **%s** 已加载",
		"en": "Memory **%s** loaded",
	},
	"msg_memory_load_footer": {
		"zh": "---\n\n💡 使用 /preview 查看最新输出，/memory list 查看所有记忆",
		"en": "---\n\n💡 Use /preview to see latest output, /memory list to see all memories",
	},
	"msg_memory_deleted": {
		"zh": "记忆 **%s** 已删除",
		"en": "Memory **%s** deleted",
	},
	"msg_memory_delete_footer": {
		"zh": "---\n\n💡 使用 /memory list 查看剩余记忆",
		"en": "---\n\n💡 Use /memory list to see remaining memories",
	},
	"msg_memory_list_title": {
		"zh": "**记忆列表（共 %d 条）**",
		"en": "**Memory List (%d)**",
	},
	"msg_memory_footer": {
		"zh": "---\n\n💡 提示: `/memory delete <name>` 删除单个记忆",
		"en": "---\n\n💡 Hint: `/memory delete <name>` to remove a memory",
	},
	"msg_no_memories": {
		"zh": "当前没有保存的记忆\n\n尝试: `/memory save <名称>` 保存当前会话状态。",
		"en": "No saved memories\n\nTry: `/memory save` to save the current session state.",
	},
	"err_memory_save": {
		"zh": "保存记忆失败: %v\n\n尝试: `/status` 检查会话状态，确认会话存在。",
		"en": "Failed to save memory: %v\n\nTry: `/status` to verify the session exists and is healthy.",
	},
	"err_memory_load": {
		"zh": "加载记忆失败: %v\n\n尝试: `/memory list` 查看可用记忆。",
		"en": "Failed to load memory: %v\n\nTry: `/memory list` to see available memories.",
	},
	"err_memory_list": {
		"zh": "获取记忆列表失败: %v\n\n尝试: `/status` 检查会话状态。",
		"en": "Failed to list memories: %v\n\nTry: `/status` to check session health.",
	},
	"err_memory_delete": {
		"zh": "删除记忆失败: %v\n\n尝试: `/memory list` 查看可用记忆，确认名称正确。",
		"en": "Failed to delete memory: %v\n\nTry: `/memory list` to verify the name exists.",
	},
	"err_memory_not_found": {
		"zh": "记忆不存在: %v\n\n尝试: `/memory list` 查看保存的记忆。",
		"en": "Memory not found: %v\n\nTry: `/memory list` to see saved memories.",
	},
	"help_preview": {
		"zh": "• /preview [n] [--full] — 预览当前会话最近 n 条输出（默认 10，最大 50；--full 显示完整内容）",
		"en": "• /preview [n] [--full] — Preview last n outputs (default 10, max 50; --full shows complete content)",
	},
	"msg_preview_title": {
		"zh": "**最近输出**",
		"en": "**Recent Output**",
	},
	"msg_no_preview": {
		"zh": "当前会话没有输出。\n\n💡 发送一条消息或命令即可获得输出",
		"en": "No output from current session.\n\n💡 Send a message or command to generate output",
	},
	"err_preview_failed": {
		"zh": "获取预览失败: %v\n\n尝试: `/status` 检查会话状态，或使用 `/page 1` 查看输出。",
		"en": "Failed to get preview: %v\n\nTry: `/status` to check session health, or `/page 1` to see outputs.",
	},
	"msg_preview_footer": {
		"zh": "---\n\n💡 使用 /page 查看更多历史输出",
		"en": "---\n\n💡 Use /page to see more output history",
	},
	"help_page": {
		"zh": "• /page [n] [ID] [--full] — 分页查看会话输出历史（每页10条；省略页码自动续读下一页；--full 显示完整内容）",
		"en": "• /page [n] [ID] [--full] — Paginated output history (10 per page; omit page number to auto-advance; --full shows complete content)",
	},
	"err_page_failed": {
		"zh": "获取分页输出失败: %v\n\n尝试: `/page 1` 从头查看，或发送命令产生新输出。",
		"en": "Failed to get paginated output: %v\n\nTry: `/page 1` to start from the beginning, or send a command to generate output.",
	},
	"err_page_invalid": {
		"zh": "无效的页码: `%s`\n\n用法: `/page <数字>` 或 `/page <会话名/ID> <数字>`。示例: `/page 3`",
		"en": "Invalid page number: `%s`\n\nUsage: `/page <number>` or `/page <session-name/ID> <number>`. Example: `/page 3`",
	},
	"msg_page_title": {
		"zh": "输出历史 — 第 %d 页",
		"en": "Output History — Page %d",
	},
	"msg_no_page": {
		"zh": "第 %d 页没有输出（可能页码超出范围）。\n\n💡 尝试发送命令以产生新输出，或使用 `/page 1` 从头查看",
		"en": "Page %d is empty (page number may be out of range).\n\n💡 Try sending a command to generate new output, or use `/page 1` to start from the beginning",
	},
	"msg_page_next": {
		"zh": "输入 `/page %d` 查看下一页 →",
		"en": "Use `/page %d` for next page →",
	},
	"msg_page_footer": {
		"zh": "第 %d/%d 页 · 共 %d 条输出",
		"en": "Page %d/%d · %d outputs total",
	},
	"help_export": {
		"zh": "• /export [ID] — 导出会话为文本文件（带时间戳的命令与输出记录）",
		"en": "• /export [ID] — Export session transcript to a text file",
	},
	"msg_suggest_cmd": {
		"zh": "未知指令 `%s`。您是否想输入 `%s`?\n\n输入 `/help` 查看所有可用命令。",
		"en": "Unknown command `%s`. Did you mean `%s`?\n\nType `/help` to see all available commands.",
	},
	"msg_suggest_multi_cmd": {
		"zh": "未知指令 `%s`。您是否想输入下列之一: %s?\n\n输入 `/help` 查看所有可用命令。",
		"en": "Unknown command `%s`. Did you mean one of: %s?\n\nType `/help` to see all available commands.",
	},
	"msg_export_usage": {
		"zh": "用法: /export [session-id] — 导出指定会话的完整记录",
		"en": "Usage: /export [session-id] — Export full session transcript",
	},
	"err_export_failed": {
		"zh": "导出失败: %v\n\n尝试: `/history` 查看命令历史，检查磁盘空间是否充足。",
		"en": "Export failed: %v\n\nTry: `/history` to review command history, or check available disk space.",
	},
	"msg_exported": {
		"zh": "会话 `%s` 已导出: `%s`（文件已发送到聊天）",
		"en": "Session `%s` exported: `%s` (file sent to chat)",
	},
	"help_history": {
		"zh": "• /history [n] [keyword] — 查看当前会话最近 n 条命令历史（默认 10，最大 50），支持按关键词过滤；--full 显示完整内容",
		"en": "• /history [n] [keyword] — Show last n commands for current session (default 10, max 50), supports keyword filtering; --full shows complete content",
	},
	"msg_history_title": {
		"zh": "**命令历史**",
		"en": "**Command History**",
	},
	"msg_no_history": {
		"zh": "当前会话没有命令历史。\n\n💡 发送消息或命令即可开始记录历史，或使用 `/search <关键词>` 查找已知输出",
		"en": "No command history for current session.\n\n💡 Send a message or command to start recording, or use `/search <keyword>` to find known output",
	},
	"err_history_failed": {
		"zh": "获取历史失败: %v\n\n尝试: `/status` 检查会话状态，或确认会话未被删除。",
		"en": "Failed to get history: %v\n\nTry: `/status` to check session health, or verify the session exists.",
	},
	"msg_history_filtered_title": {
		"zh": "**命令历史（过滤: `%s`）**",
		"en": "**Command History (filtered: `%s`)**",
	},
	"msg_history_no_match": {
		"zh": "历史命令中没有匹配 `%s` 的内容。\n\n尝试: `/history 50` 查看更多历史，或 `/search %s` 搜索输出内容。",
		"en": "No command history matches `%s`.\n\nTry: `/history 50` to browse more history, or `/search %s` to search output content.",
	},
	"msg_history_total": {
		"zh": "---\n\n显示 %d/%d 条命令",
		"en": "---\n\nShowing %d/%d commands",
	},
	"msg_history_total_filtered": {
		"zh": "---\n\n匹配 %d/%d 条命令",
		"en": "---\n\n%d/%d commands match filter",
	},
	"msg_history_footer": {
		"zh": "---\n\n💡 使用 /redo <n> 重发命令，/copy <n> 复制文本，/queue 查看队列",
		"en": "---\n\n💡 Use /redo <n> to replay, /copy <n> to copy text, /queue to check queue",
	},
	"help_dashboard": {
		"zh": "• /dashboard [--full] — 活跃会话仪表板（显示运行中/空闲/等待审批的会话及最后命令与输出片段；--full 显示完整内容）",
		"en": "• /dashboard [--full] — Active session dashboard (shows running/idle/waiting sessions with last command and output snippet; --full shows complete content)",
	},
	"msg_dashboard_title": {
		"zh": "活跃会话仪表板 (%d)",
		"en": "Active Session Dashboard (%d)",
	},
	"msg_no_active_dashboard": {
		"zh": "当前没有活跃会话（运行中 / 空闲 / 等待审批）。\n\n尝试: `/new` 创建会话，或 `/restart` 恢复已停止的会话。",
		"en": "No active sessions (running / idle / waiting for approval).\n\nTry: `/new` to create one, or `/restart` to resume a stopped session.",
	},
	"help_pin": {
		"zh": "• /pin [ID] — 置顶/取消置顶会话（置顶后在 /list 中排在最前面并显示 📍 标记；无参数则操作当前会话）",
		"en": "• /pin [ID] — Pin/unpin a session (pinned sessions appear first in /list with 📍 marker; defaults to current session)",
	},
	"msg_pin_usage": {
		"zh": "用法: /pin [session-id] — 置顶或取消置顶指定会话（无参数则操作当前会话）",
		"en": "Usage: /pin [session-id] — Pin or unpin a session (defaults to current session)",
	},
	"msg_pinned": {
		"zh": "会话 `%s` 已置顶 📍",
		"en": "Session `%s` pinned 📍",
	},
	"msg_unpinned": {
		"zh": "会话 `%s` 已取消置顶",
		"en": "Session `%s` unpinned",
	},
	"msg_pin_footer": {
		"zh": "---\n\n💡 使用 /list 查看会话状态，/find 搜索会话",
		"en": "---\n\n💡 Use /list to check session status, /find to search",
	},
	"msg_pinned_title": {
		"zh": "已置顶会话",
		"en": "Pinned Sessions",
	},
	"msg_no_pinned": {
		"zh": "当前没有置顶的会话。使用 `/pin <ID>` 置顶会话。",
		"en": "No pinned sessions. Use `/pin <ID>` to pin a session.",
	},
	"help_template": {
		"zh": "• /template [--full] — 列出模板（--full 显示完整内容） | save <name> <text> — 保存 | show <name> — 查看 | run <name> — 运行 | delete <name> — 删除 | clear — 清空",
		"en": "• /template [--full] — List templates (--full shows complete content) | save <name> <text> — Save | show <name> — Show | run <name> — Run | delete <name> — Delete | clear — Clear all",
	},
	"msg_template_usage": {
		"zh": "用法: /template [save <name> <text> | run <name> | delete <name> | clear] — 管理可复用命令模板",
		"en": "Usage: /template [save <name> <text> | run <name> | delete <name> | clear] — Manage reusable command templates",
	},
	"msg_template_invalid_suggest": {
		"zh": "无效的 template 子命令 `%s`。您是不是想输入 `%s`？\n\n可用: show, save, run, delete, clear",
		"en": "Invalid template subcommand `%s`. Did you mean `%s`?\n\nAvailable: show, save, run, delete, clear",
	},
	"msg_template_save_usage": {
		"zh": "用法: /template save <name> <text> — 保存模板",
		"en": "Usage: /template save <name> <text> — Save a template",
	},
	"msg_template_run_usage": {
		"zh": "用法: /template run <name> — 运行模板",
		"en": "Usage: /template run <name> — Run a template",
	},
	"msg_template_delete_usage": {
		"zh": "用法: /template delete <name> — 删除模板",
		"en": "Usage: /template delete <name> — Delete a template",
	},
	"msg_template_show_usage": {
		"zh": "用法: /template show <name> — 查看模板内容",
		"en": "Usage: /template show <name> — Show template content",
	},
	"msg_template_saved": {
		"zh": "模板 `%s` 已保存",
		"en": "Template `%s` saved",
	},
	"msg_template_deleted": {
		"zh": "模板 `%s` 已删除",
		"en": "Template `%s` deleted",
	},
	"msg_template_not_found": {
		"zh": "模板 `%s` 不存在",
		"en": "Template `%s` not found",
	},
	"msg_template_running": {
		"zh": "模板 `%s` 已发送到会话 `%s`",
		"en": "Template `%s` sent to session `%s`",
	},
	"msg_no_templates": {
		"zh": "当前没有保存的模板。使用 `/template save <name> <text>` 创建一个。",
		"en": "No templates saved. Use `/template save <name> <text>` to create one.",
	},
	"msg_template_list_title": {
		"zh": "已保存的模板",
		"en": "Saved Templates",
	},
	"msg_templates_cleared": {
		"zh": "所有模板已清空",
		"en": "All templates cleared",
	},
	"msg_template_footer": {
		"zh": "---\n\n💡 使用 /template list 查看所有模板，/template show <名称> 查看内容，/template run <名称> 运行模板",
		"en": "---\n\n💡 Use /template list to see all templates, /template show <name> to view, /template run <name> to execute",
	},
	"msg_template_run_footer": {
		"zh": "---\n\n💡 使用 /template list 查看所有模板，/template show <name> 查看模板内容",
		"en": "---\n\n💡 Use /template list to see all templates, /template show <name> to view template content",
	},
	"help_redo": {
		"zh": "• /redo <n|keyword> — 重新发送第 n 条命令，或最近匹配关键词的命令",
		"en": "• /redo <n|keyword> — Re-send the n-th command, or the most recent command matching a keyword",
	},
	"help_copy": {
		"zh": "• /copy <n|keyword> [ID] — 复制第 n 条或匹配关键词的命令文本（不发送，方便修改后重发）",
		"en": "• /copy <n|keyword> [ID] — Copy the n-th or keyword-matching command text (does not send, useful for editing before resending)",
	},
	"msg_redo_usage": {
		"zh": "用法: /redo <n|keyword> — 重新发送第 n 条命令，或最近匹配关键词的命令",
		"en": "Usage: /redo <n|keyword> — Re-send the n-th command, or the most recent command matching a keyword",
	},
	"msg_redo_out_of_range": {
		"zh": "历史中没有第 %d 条命令（共 %d 条）。",
		"en": "No command #%d in history (total %d).",
	},
	"err_redo_invalid": {
		"zh": "无效的命令序号: `%d`。序号必须从 1 开始（1 = 最新命令）。",
		"en": "Invalid command number: `%d`. Numbers must start from 1 (1 = newest command).",
	},
	"err_copy_invalid": {
		"zh": "无效的命令序号: `%d`。序号必须从 1 开始（1 = 最新命令）。",
		"en": "Invalid command number: `%d`. Numbers must start from 1 (1 = newest command).",
	},
	"err_limit_invalid": {
		"zh": "无效的显示数量: `%d`。数量必须是正整数。",
		"en": "Invalid limit: `%d`. The limit must be a positive number.",
	},
	"msg_redo_blocked": {
		"zh": "第 n 条命令已被拦截，无法重发: %s",
		"en": "Command was blocked and cannot be re-sent: %s",
	},
	"msg_redo_sent": {
		"zh": "已重发第 %d 条命令: %s",
		"en": "Re-sent command #%d: %s",
	},
	"help_timeline": {
		"zh": "• /timeline [ID] [--full] — 会话活动时间线（命令、输出、审批事件按时间合并；--full 显示完整内容）",
		"en": "• /timeline [ID] [--full] — Session activity timeline (commands, outputs, and approval events merged chronologically; --full shows complete content)",
	},
	"msg_timeline_title": {
		"zh": "%s 活动时间线",
		"en": "%s Activity Timeline",
	},
	"msg_no_timeline": {
		"zh": "该会话没有活动记录。\n\n尝试: 发送一条消息或命令来开始会话，或使用 `/history` 查看输出历史",
		"en": "No activity records for this session.\n\nTry: send a message or command to start the session, or use `/history` to see output records",
	},
	"msg_timeline_created": {
		"zh": "会话已创建 (%s / %s)",
		"en": "Session created (%s / %s)",
	},
	"msg_timeline_blocked": {
		"zh": " (已阻止: %s)",
		"en": " (blocked: %s)",
	},
	"msg_timeline_output_lines": {
		"zh": "%d 行输出",
		"en": "%d lines of output",
	},
	"msg_timeline_output_more": {
		"zh": "... (还有 %d 行)",
		"en": "... (%d more lines)",
	},
	"msg_timeline_approval": {
		"zh": "审批 %s: %s",
		"en": "Approval %s: %s",
	},
	"msg_timeline_footer": {
		"zh": "---\n\n📊 共 %d 个事件（命令 %d · 输出 %d · 审批 %d）",
		"en": "---\n\n📊 %d events (commands %d · outputs %d · approvals %d)",
	},
	"help_env": {
		"zh": "• /env [project] — 查看项目级环境变量（默认当前会话所属项目）",
		"en": "• /env [project] — Show project-level environment variables (defaults to current session's project)",
	},
	"msg_env_title": {
		"zh": "项目 `%s` 的环境变量",
		"en": "Environment Variables for Project `%s`",
	},
	"msg_env_empty": {
		"zh": "该项目没有配置环境变量。",
		"en": "No environment variables configured for this project.",
	},
	"msg_env_footer": {
		"zh": "---\n\n共 %d 个环境变量\n\n",
		"en": "---\n\n%d environment variable(s)",
	},
	"msg_bulk_approval_done": {
		"zh": "已 %s %d/%d 个审批请求",
		"en": "%s %d/%d approval requests",
	},
	"msg_bulk_approval_failed": {
		"zh": "以下会话的审批处理失败: %s",
		"en": "Approval processing failed for sessions: %s",
	},
	"msg_approval_footer": {
		"zh": "---\n\n💡 使用 /approvals 查看剩余审批请求",
		"en": "---\n\n💡 Use /approvals to see remaining requests",
	},
	"msg_redo_keyword_sent": {
		"zh": "已重发包含 `%s` 的命令: %s",
		"en": "Re-sent command containing `%s`: %s",
	},
	"msg_redo_no_match": {
		"zh": "历史命令中没有匹配 `%s` 的内容。",
		"en": "No command history matches `%s`.",
	},
	"msg_redo_footer": {
		"zh": "---\n\n💡 使用 /history 查看完整历史，/queue 查看发送队列",
		"en": "---\n\n💡 Use /history to review full history, /queue to check the send queue",
	},
	"msg_copy_usage": {
		"zh": "用法: /copy <n|keyword> [ID] — 复制第 n 条或匹配关键词的命令文本",
		"en": "Usage: /copy <n|keyword> [ID] — Copy the n-th or keyword-matching command text",
	},
	"msg_copy_result": {
		"zh": "第 %d 条命令:\n```\n%s\n```",
		"en": "Command #%d:\n```\n%s\n```",
	},
	"msg_copy_keyword_result": {
		"zh": "匹配 `%s` 的命令:\n```\n%s\n```",
		"en": "Command matching `%s`:\n```\n%s\n```",
	},
	"msg_copy_no_match": {
		"zh": "历史命令中没有匹配 `%s` 的内容。",
		"en": "No command history matches `%s`.",
	},
	"msg_hint_title": {
		"zh": "💡 **操作建议**",
		"en": "💡 **Hints**",
	},
	"msg_hint_no_sessions": {
		"zh": "你还没有任何会话。试试 `/new` 创建一个，或输入 `/welcome` 查看快速入门指南。",
		"en": "You don't have any sessions yet. Try `/new` to create one, or `/welcome` for a quick start guide.",
	},
	"msg_hint_waiting_approval": {
		"zh": "⏳ 你有 %d 个会话正在等待审批（如 **%s**）。使用 `/approve` 或 `/reject` 进行处理。",
		"en": "⏳ You have %d session(s) waiting for approval (e.g. **%s**). Use `/approve` or `/reject` to resolve.",
	},
	"msg_hint_active": {
		"zh": "✅ 活跃会话 **%s** %s%s。直接发送消息即可继续对话。",
		"en": "✅ Active session **%s** %s%s. Send a message directly to continue.",
	},
	"msg_hint_idle_warn": {
		"zh": "（已空闲 %s，可能会被自动停止）",
		"en": " (idle for %s, may be auto-stopped)",
	},
	"msg_hint_stopped": {
		"zh": "⏹️ 你有 %d 个已停止的会话（如 %s）。使用 `/restart <name>` 恢复，或 `/cleanup` 清理。",
		"en": "⏹️ You have %d stopped session(s) (e.g. %s). Use `/restart <name>` to resume, or `/cleanup` to remove.",
	},
	"msg_hint_queue": {
		"zh": "📥 当前会话队列中有 %d 条待处理命令。使用 `/queue` 查看，`/clear` 清空。",
		"en": "📥 Current session queue has %d pending command(s). Use `/queue` to view, `/clear` to clear.",
	},
	"msg_hint_quota": {
		"zh": "⚠️ 会话数量接近上限（%d/%d）。建议用 `/cleanup` 清理旧会话。",
		"en": "⚠️ Session count is near the limit (%d/%d). Consider `/cleanup` to remove old sessions.",
	},
	"msg_hint_stale": {
		"zh": "🕐 有 %d 个会话超过 30 分钟未活动。使用 `/stale` 查看详情，或 `/stale --stop-all` 批量停止",
		"en": "🕐 %d session(s) have been idle for over 30 minutes. Use `/stale` for details, or `/stale --stop-all` to bulk stop",
	},
	"msg_hint_all_good": {
		"zh": "✨ 一切正常！活跃会话运行中，没有需要处理的事项。",
		"en": "✨ All good! Active sessions are running, nothing needs attention.",
	},
	"msg_hint_footer": {
		"zh": "---\n\n💬 输入 `/help` 查看所有可用命令",
		"en": "---\n\n💬 Type `/help` to see all available commands",
	},
	"msg_bulk_stopped": {
		"zh": "已停止 %d 个会话，失败 %d 个。",
		"en": "Stopped %d session(s), %d failed.",
	},
	"msg_bulk_restarted": {
		"zh": "已重启 %d 个会话，失败 %d 个。",
		"en": "Restarted %d session(s), %d failed.",
	},
	"msg_bulk_cancelled": {
		"zh": "已中断 %d 个会话，失败 %d 个。",
		"en": "Cancelled %d session(s), %d failed.",
	},
	"msg_bulk_cleared": {
		"zh": "共清空 %d 条命令（涉及 %d 个会话，失败 %d 个）。",
		"en": "Cleared %d commands total (%d session(s), %d failed).",
	},
	"msg_bulk_protected": {
		"zh": "已保护 %d 个会话，失败 %d 个。",
		"en": "Protected %d session(s), %d failed.",
	},
	"msg_bulk_unprotected": {
		"zh": "已取消保护 %d 个会话，失败 %d 个。",
		"en": "Unprotected %d session(s), %d failed.",
	},
	"msg_stale_title": {
		"zh": "**空闲会话**（共 %d 个会话超过 %s 未活动）",
		"en": "**Stale Sessions** (%d session(s) idle longer than %s)",
	},
	"err_stale_invalid": {
		"zh": "无效的空闲时间: `%s`\n\n格式: 数字（分钟）或 Go duration 格式。示例: `/stale 30m` · `/stale 1h` · `/stale 2h30m` · `/stale 60`（60 分钟）",
		"en": "Invalid idle threshold: `%s`\n\nFormat: a number (minutes) or Go duration syntax. Examples: `/stale 30m` · `/stale 1h` · `/stale 2h30m` · `/stale 60` (60 minutes)",
	},
	"msg_no_stale": {
		"zh": "没有超过 %s 未活动的会话。\n\n所有会话都很活跃！可用 `/list` 查看全部会话。",
		"en": "No sessions idle longer than %s.\n\nAll sessions are active! Use `/list` to see all sessions.",
	},
	"msg_stale_footer": {
		"zh": "---\n\n💡 使用 `/stop <name>` 停止，或 `/cleanup` 清理已停止的会话",
		"en": "---\n\n💡 Use `/stop <name>` to stop, or `/cleanup` to remove stopped sessions",
	},
	"msg_stale_stopped": {
		"zh": "已批量停止过时会话：成功 %d 个，失败 %d 个，跳过受保护 %d 个。",
		"en": "Bulk stopped stale sessions: %d succeeded, %d failed, %d protected skipped.",
	},
	"msg_stale_cleanup_hint": {
		"zh": "---\n\n💡 已停止的会话可以使用 `/cleanup` 清理",
		"en": "---\n\n💡 Stopped sessions can be cleaned up with `/cleanup`",
	},
	"msg_stale_dry_run": {
		"zh": "**预览模式** — 发现 %d 个过时会话（将停止 %d 个，跳过受保护 %d 个）：",
		"en": "**Dry Run** — Found %d stale sessions (%d will be stopped, %d protected skipped):",
	},
	"msg_stale_dry_run_footer": {
		"zh": "---\n\n💡 确认无误后，使用 `/stale --stop-all` 执行实际停止操作",
		"en": "---\n\n💡 If the preview looks correct, run `/stale --stop-all` to actually stop them",
	},
	"msg_sendto_usage": {
		"zh": "用法: /sendto [session-id/name] <命令> — 向指定会话发送命令。省略 session 时发送到当前活跃会话",
		"en": "Usage: /sendto [session-id/name] <command> — Send a command to a session. Omit session to send to the active one",
	},
	"msg_sendto_sent": {
		"zh": "已发送命令 `%s` 到会话 `%s`（未切换当前会话）",
		"en": "Sent command `%s` to session `%s` (current session unchanged)",
	},
	"msg_sendto_queue": {
		"zh": "该会话队列: %d/%d",
		"en": "Target queue: %d/%d",
	},
	"msg_clone_footer": {
		"zh": "---\n\n💡 使用 /list 查看克隆的会话，/attach 开始使用",
		"en": "---\n\n💡 Use /list to see the cloned session, /attach to start using it",
	},
	"msg_config_footer": {
		"zh": "---\n\n💡 在配置文件中修改设置后重启服务生效",
		"en": "---\n\n💡 Edit the configuration file and restart the service to apply changes",
	},
	"msg_copy_footer": {
		"zh": "---\n\n💡 使用 /redo 重放命令，/history 查看完整历史",
		"en": "---\n\n💡 Use /redo to replay the command, /history to see more",
	},
	"msg_count_footer": {
		"zh": "---\n\n💡 使用 /page 浏览输出，/timeline 查看会话时间线",
		"en": "---\n\n💡 Use /page to browse outputs, /timeline for session timeline",
	},
	"msg_dashboard_footer": {
		"zh": "---\n\n💡 使用 /list 查看详细会话信息，/status 查看系统状态",
		"en": "---\n\n💡 Use /list for detailed session info, /status for system status",
	},
	"msg_export_footer": {
		"zh": "---\n\n💡 使用 /timeline 查看可视化摘要，/history 查看命令详情",
		"en": "---\n\n💡 Use /timeline for a visual summary, /history for command details",
	},
	"msg_find_footer": {
		"zh": "---\n\n💡 使用 /find state:running 筛选状态，/tag add 给会话打标签",
		"en": "---\n\n💡 Use /find state:running to filter by state, /tag add to organize sessions",
	},
	"msg_lang_footer": {
		"zh": "---\n\n💡 语言已切换。使用 /help 查看本地化指令指南",
		"en": "---\n\n💡 Language updated. Use /help to see localized command guides",
	},
	"msg_queue_footer": {
		"zh": "---\n\n💡 使用 /clear 清空队列，/cancel 发送中断信号",
		"en": "---\n\n💡 Use /clear to drain the queue, /cancel to send an interrupt",
	},
	"msg_quota_footer": {
		"zh": "---\n\n💡 使用 /cleanup 清理已停止的会话，/delete 删除指定会话",
		"en": "---\n\n💡 Use /cleanup to remove stopped sessions, /delete to remove specific ones",
	},
	"msg_stats_footer": {
		"zh": "---\n\n💡 使用 /count 查看详细输出统计，/timeline 查看历史时间线",
		"en": "---\n\n💡 Use /count for detailed output statistics, /timeline for history",
	},
	"msg_status_footer": {
		"zh": "---\n\n💡 使用 /doctor 诊断问题，/config 查看完整配置",
		"en": "---\n\n💡 Use /doctor to diagnose issues, /config to view configuration",
	},
	"msg_summary_footer": {
		"zh": "---\n\n💡 使用 /export 保存结果，/sendto 向其他会话发送命令",
		"en": "---\n\n💡 Use /export to save results, /sendto to route commands",
	},
	"msg_tag_list_footer": {
		"zh": "---\n\n💡 使用 /find tag: 按标签搜索，/tag add 添加更多标签",
		"en": "---\n\n💡 Use /find tag: to search by tag, /tag add to add more",
	},
	"msg_template_list_footer": {
		"zh": "---\n\n💡 使用 /template show <名称> 查看详情，/template run <名称> 运行模板",
		"en": "---\n\n💡 Use /template show <name> to view details, /template run <name> to execute",
	},
	"msg_uptime_footer": {
		"zh": "---\n\n💡 使用 /status 查看完整系统概览，/version 查看构建详情",
		"en": "---\n\n💡 Use /status for full system overview, /version for build details",
	},
	"msg_version_footer": {
		"zh": "---\n\n💡 使用 /status 查看运行时健康状态，/doctor 运行诊断",
		"en": "---\n\n💡 Use /status for runtime health, /doctor for diagnostics",
	},
	"msg_whoami_footer": {
		"zh": "---\n\n💡 使用 /quota 查看资源使用详情，/list 管理会话",
		"en": "---\n\n💡 Use /quota to see resource usage, /list to manage sessions",
	},
	"msg_provider_switch_footer": {
		"zh": "---\n\n💡 使用 /model 查看当前模型，/session 查看完整会话信息",
		"en": "---\n\n💡 Use /model to check current model, /session for full session details",
	},
	"msg_model_switch_footer": {
		"zh": "---\n\n💡 使用 /provider 切换 AI 类型，/session 查看完整信息",
		"en": "---\n\n💡 Use /provider to switch AI type, /session for full details",
	},
	"msg_mode_switch_footer": {
		"zh": "---\n\n💡 使用 /mode 查看当前模式说明，/help mode 了解各模式差异",
		"en": "---\n\n💡 Use /mode to see current mode, /help mode to learn differences",
	},
	"msg_running_footer": {
		"zh": "---\n\n💡 使用 /attach <ID> 接管会话，/queue <ID> 查看发送队列",
		"en": "---\n\n💡 Use /attach <ID> to attach, /queue <ID> to check the send queue",
	},
	"msg_approvals_footer": {
		"zh": "---\n\n💡 使用 /approve <ID> 通过，/reject <ID> 拒绝，/queue <ID> 查看发送队列",
		"en": "---\n\n💡 Use /approve <ID> to approve, /reject <ID> to reject, /queue <ID> to check queue",
	},
	"msg_search_footer": {
		"zh": "---\n\n💡 使用 `/search --all` 在所有会话中搜索，或使用 `/history 20` 浏览更多输出",
		"en": "---\n\n💡 Use `/search --all` to search across all sessions, or `/history 20` to browse more",
	},
	"msg_time_footer": {
		"zh": "---\n\n💡 使用 /uptime 查看服务运行时间，/status 查看系统状态",
		"en": "---\n\n💡 Use /uptime for service uptime, /status for system status",
	},
	"msg_admin_footer": {
		"zh": "---\n\n💡 使用 /admin list 查看用户，/whoami 查看当前身份",
		"en": "---\n\n💡 Use /admin list to see users, /whoami for your role",
	},
	"msg_sendto_footer": {
		"zh": "---\n\n💡 使用 /queue <会话ID> 查看发送队列",
		"en": "---\n\n💡 Use /queue <session-id> to check the send queue",
	},
}
