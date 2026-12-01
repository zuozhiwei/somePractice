export const learningViews = [
  { key: 'world', label: '世界地图', description: '在地图上探索关卡' },
  { key: 'project', label: '项目路线', description: '查看五个项目的成果与下一项任务' },
  { key: 'story', label: '章节目录', description: '按章节查找关卡' },
  { key: 'tree', label: '技能树', description: '按技能查找练习' },
  { key: 'archive', label: '往期课程', description: '查阅旧教程和历史提交' }
]

export function learningView(value) {
  return learningViews.find(item => item.key === value)?.key || 'world'
}
