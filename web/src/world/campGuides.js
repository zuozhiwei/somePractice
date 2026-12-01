export const campGuides = [
  { name:'柳听风', role:'山村引路人', greeting:'先在电脑上建个文件夹。让第一张网页显示你的名字，再把介绍做成两页。' },
  { name:'许望潮', role:'港口领航人', greeting:'做一份能添加、完成和删除的清单。关掉网页再打开，原来的事情都要找得到。' },
  { name:'石砚', role:'矿道老匠', greeting:'让网页把数据交给 Java，再到 SQLite 核对刚才填写的内容。' },
  { name:'沈长安', role:'守关校尉', greeting:'每次替换一层技术。最后用两个虚构账号试一遍，各人只能操作自己的任务。' },
  { name:'杜衡', role:'机关坊主', greeting:'把系统放到教学服务器。更新前留一份备份，让同学能从新版本找到原来的任务。' },
  { name:'白霁', role:'雪岭向导', greeting:'讨论变长以后，试试下一页的加载速度。把帖子隐藏，再确认缓存也及时更新。' },
  { name:'陆观星', role:'观星阁主', greeting:'先部署试运行版。找一台没装开发工具的手机，走一遍体验。' },
  { name:'闻知行', role:'会试掌卷使', greeting:'收集同学试用的意见，修一个影响体验的问题，再分享你的正式作品链接。' }
]

export function guideFor(index) {
  return campGuides[index % campGuides.length]
}
