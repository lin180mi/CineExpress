package automation

import (
	"context"
	"strings"

	"litepan/internal/domain"
	"litepan/internal/eventbus"
)

func (s *Service) onOrganizeCompleted(ctx context.Context, event eventbus.MediaOrganizeCompleted) {
	rows, err := s.rules.List(ctx, false)
	if err != nil {
		s.log.Warn("读取整理完成触发列表失败", "err", err)
		return
	}
	for _, rule := range rows {
		if rule == nil || rule.Status != domain.AutomationStatusRunning || rule.TriggerType != domain.AutomationTriggerOrganizeDone {
			continue
		}
		cfg := decodeMap(rule.TriggerConfig)
		if anyString(cfg["organize_task_id"]) != event.TaskID {
			continue
		}
		accountID, targetID, err := s.organizeDoneScope(ctx, cfg, decodeActions(rule.Actions))
		if err != nil || accountID != event.AccountID || targetID != event.TargetRootID {
			s.log.Warn("整理完成联动的目标目录已变化", "rule_id", rule.ID, "err", err)
			continue
		}
		s.submitJob(queuedRun{ruleID: rule.ID, triggerSource: domain.AutomationTriggerOrganizeDone, files: event.Files, works: event.Works, episodes: event.Episodes}, false)
	}
}

// Use the cloud directory ID so renames and similarly named folders cannot bind the wrong task.
func (s *Service) organizeDoneScope(ctx context.Context, cfg map[string]any, actions []RuleAction) (int64, string, error) {
	id := strings.TrimSpace(anyString(cfg["organize_task_id"]))
	if id == "" {
		return 0, "", domain.Errorf(domain.CodeValidation, "请选择完成后触发联动的整理任务")
	}
	task, err := s.organize.GetTask(ctx, id)
	if err != nil {
		return 0, "", err
	}
	taskCfg := decodeMap(task.Config)
	targetID := strings.TrimSpace(anyString(taskCfg["target_root_id"]))
	if task.AccountID <= 0 || targetID == "" || targetID == "0" || anyString(taskCfg["action_type"]) != "move" {
		return 0, "", domain.Errorf(domain.CodeValidation, "请为此联动使用已选择目标目录的移动整理任务")
	}
	for _, action := range actions {
		switch action.Type {
		case domain.AutomationActionOrganize:
			return 0, "", domain.Errorf(domain.CodeValidation, "整理完成联动不可再次执行整理任务")
		case domain.AutomationActionStrm, domain.AutomationActionStrmScrape:
			strmTask, err := s.strm.GetTask(ctx, int64(anyInt(action.Params["task_id"])))
			if err != nil {
				return 0, "", err
			}
			if strmTask.AccountID != task.AccountID || strmTask.ParentID != targetID || !strmTask.Recursive {
				return 0, "", domain.Errorf(domain.CodeValidation, "STRM 任务须使用相同账号，递归扫描整理目标目录")
			}
		}
	}
	return task.AccountID, targetID, nil
}
