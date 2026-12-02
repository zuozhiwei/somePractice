const n={NONE:"待提交",PENDING:"待审核",AI_REVIEWED:"待人工审核",APPROVED:"已通过",REJECTED:"未通过"};function t(E){return n[E]||"未知状态"}function e(E){return E==="PENDING"||E==="AI_REVIEWED"}export{e as a,t as s};
