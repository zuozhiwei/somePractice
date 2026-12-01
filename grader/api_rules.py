"""Checks for the task-list HTTP, database and account contracts."""
import contextlib
import re

from playwright.sync_api import expect

from runtime import API, TITLE_A, TITLE_B, verify

MISSING = 987654321
TASKS = "/api/tasks"
AUTH = "/api/auth/"
PASSWORD = "Study123!"


def hello_rules(number, browser, front, c):
    def hello(name, answer):
        ctx=browser.new_context()
        try:
            res=c.api(ctx,"GET","/api/hello"+name,200)
            verify(res.text()==answer,"问候语与所传姓名不一致")
            verify("text/plain" in res.headers.get("content-type",""),"问候接口需要返回 UTF-8 文本")
        finally:
            ctx.close()

    def echo():
        with c.page_at(browser,front) as (ctx,_):
            res=c.api(ctx,"POST","/api/echo-task",200,{"title":"  "+TITLE_A+"  "})
            verify(res.json().get("data")=={"title":TITLE_A},"data.title 没有按约定去掉首尾空格")

    def invalid():
        with c.page_at(browser,front) as (ctx,_):
            for title in ("","   "):
                res=c.api(ctx,"POST","/api/echo-task",400,{"title":title})
                verify(re.search("空|必填|输入任务标题",res.json().get("message","")),"空内容响应应说明如何修改标题")

    def front_echo():
        with c.page_at(browser,front) as (_,page):
            button=page.get_by_role("button",name=re.compile("接收|提交|发送|添加任务"))
            expect(button).to_have_count(1)
            field=page.get_by_label("任务标题",exact=True)
            message=page.get_by_test_id("message")
            field.fill(TITLE_B)
            button.click()
            expect(message).to_contain_text(TITLE_B)
            expect(message).to_contain_text(re.compile("接收"))
            field.fill("")
            button.click()
            c.shows_empty_error(page)

    if number==13:
        return [("缺省姓名时返回「你好，同学」",lambda:hello("","你好，同学")),
                ("小林收到正确的中文问候",lambda:hello("?name=%E5%B0%8F%E6%9E%97","你好，小林")),
                ("换成小周后问候随之改变",lambda:hello("?name=%E5%B0%8F%E5%91%A8","你好，小周"))]
    return [("接口接收并去掉标题首尾空格",echo),("空字符串及纯空格都返回 400",invalid),
            ("页面分别显示接收成功和空标题提示",front_echo)]


def vue_rules(browser,rt,c):
    def opened():
        with c.page_at(browser,rt.front) as (_,page):
            expect(page.locator("#app > *").first).to_be_visible()

    def titles():
        with c.page_at(browser,rt.front) as (_,page):
            expect(c.rows(page)).to_have_count(3)
            actual=c.snapshot_page(page)
            ids=[row["id"] for row in actual]
            verify(all(ids) and len(set(ids))==3,"三行都应有独立任务 ID")
            for row,title in zip(actual,(TITLE_A,TITLE_B,TITLE_A)):
                verify(title in row["text"],"三行按 A、B、A 顺序显示")

    def states():
        with c.page_at(browser,rt.front) as (_,page):
            expect(c.rows(page)).to_have_count(3)
            verify([r["completed"] for r in c.snapshot_page(page)]==[False,True,False],"三行状态应为未完成、已完成、未完成")

    return [("Vue 启动并显示任务",opened),("三条示例及独立编号正确",titles),("完成状态可以区分",states)]


def task_rules(number,browser,rt,fixture,unique,c):
    a,b=[r[0] for r in fixture]
    seed=dict((id,(title,state)) for id,title,state in fixture)

    @contextlib.contextmanager
    def page(reset=True):
        if reset:
            rt.reset(fixture)
        with c.page_at(browser,rt.front) as (ctx,p):
            yield ctx,p

    def snapshot(ctx):
        actual,count=c.array(c.api(ctx,"GET",TASKS,200))
        verify(len(actual)==count and actual==rt.rows(),"接口与测试库的 ID、标题或状态不一致")
        return actual

    def read(reset=True):
        with page(reset) as (ctx,p):
            c.assert_page(p,snapshot(ctx))

    def empty():
        rt.reset([])
        with page(False) as (ctx,p):
            verify(snapshot(ctx)=={},"空库应返回 data=[]")
            c.assert_page(p,{})

    def refreshed():
        with page() as (ctx,p):
            c.assert_page(p,snapshot(ctx))
            new=unique("换一个标题")
            rt.exec_db("UPDATE tasks SET title=? WHERE id=?",(new,b))
            p.reload(wait_until="domcontentloaded")
            c.assert_page(p,snapshot(ctx))
            expect(c.row(p,b)).to_contain_text(new)

    def post(ctx,title):
        id,actual,state=c.one(c.api(ctx,"POST",TASKS,201,{"title":title}))
        verify(actual==title.strip() and not state and rt.rows().get(id)==(actual,False),"新记录 ID、去空格后的标题或默认状态与写库结果不一致")
        return id

    def page_post(ctx,p,title):
        with p.expect_response(lambda r:r.url.endswith(TASKS) and r.request.method=="POST",timeout=4600) as pending:
            c.enter_title(p,title)
        res=pending.value
        verify(res.status==201,"网页新增没有收到 HTTP 201")
        id,actual,state=c.one(res)
        verify(actual==title.strip() and not state and rt.rows().get(id)==(actual,False),"网页所建记录没有写入测试库")
        expect(c.row(p,id)).to_contain_text(actual)
        return id

    def create(quoted=False,reload=False):
        with page() as (ctx,p):
            id=page_post(ctx,p,unique(TITLE_B if reload else TITLE_A))
            if quoted:
                post(ctx,unique("O'Neil的任务"))
            if reload:
                p.reload(wait_until="domcontentloaded")
                expect(c.row(p,id)).to_contain_text(unique(TITLE_B))
            snapshot(ctx)

    def validation(use_page=False):
        with page() as (ctx,p):
            before=rt.rows()
            if use_page:
                c.enter_title(p,"   ")
                c.shows_empty_error(p)
                c.assert_page(p,before)
            for title in ("","   "):
                res=c.api(ctx,"POST",TASKS,400,{"title":title})
                verify(re.search("空|必填|输入任务标题",res.json().get("message","")),"接口应明确提示标题不能为空")
            verify(rt.rows()==before,"非法标题仍然写入了数据库")

    def patch(ctx,id,state):
        new_id,title,actual=c.one(c.api(ctx,"PATCH",f"{TASKS}/{id}",200,{"completed":state}))
        verify(new_id==id and actual==state and rt.rows().get(id)==(title,state),"改变完成状态没有保存到指定 ID")

    def patch_both(use_page=False):
        with page() as (ctx,p):
            for state in (True,False):
                if use_page:
                    with p.expect_response(lambda r:r.url.endswith(f"{TASKS}/{a}") and r.request.method=="PATCH",timeout=4600) as response:
                        c.change_state(c.row(p,a),state)
                    verify(response.value.status==200,"网页状态更新应收到 HTTP 200")
                    expect(c.row(p,a)).to_be_visible()
                else:
                    patch(ctx,a,state)
                verify(rt.rows()[a][1]==state,"任务的完成状态与数据库不一致")
                if use_page:
                    c.assert_page(p,snapshot(ctx))

    def other_patch():
        with page() as (ctx,_):
            patch(ctx,a,True)
            c.api(ctx,"PATCH",f"{TASKS}/{MISSING}",404,{"completed":True})
            verify(rt.rows()=={**seed,a:(seed[a][0],True)},"对 A 或不存在的 ID 操作改变了其他记录")

    def remove(use_page=False, only=False, repeat=True):
        duplicate=(419,fixture[0][1],True)
        rt.reset(fixture+[duplicate])
        with page(False) as (ctx,p):
            if use_page:
                with p.expect_response(lambda r:r.url.endswith(f"{TASKS}/419") and r.request.method=="DELETE",timeout=4600) as expected:
                    c.delete(c.row(p,419))
                verify(expected.value.status==204,"网页删除应收到 HTTP 204")
            else:
                c.api(ctx,"DELETE",f"{TASKS}/419",204)
            if repeat:
                c.api(ctx,"DELETE",f"{TASKS}/419",404)
            if number==22:
                c.api(ctx,"PATCH",f"{TASKS}/{MISSING}",404,{"completed":True})
            values=snapshot(ctx)
            if not use_page:
                p.reload(wait_until="domcontentloaded")
            expect(c.row(p,419)).to_have_count(0)
            verify(419 not in values,"删除后仍能找到目标 ID")
            if not only:
                verify(values==seed,"删除改变了其他记录，或删除了同名的 A")

    def retain(action):
        with page() as (ctx,p):
            if action=="create":
                post(ctx,unique("重启后还在"))
            elif action=="toggle":
                patch(ctx,a,True)
            else:
                c.api(ctx,"DELETE",f"{TASKS}/{b}",204)
            before=snapshot(ctx)
        rt.restart()
        with page(False) as (ctx,_):
            verify(snapshot(ctx)==before,"真实进程重启后的记录与重启前不一致")

    def requery():
        with page() as (ctx,_):
            title=unique("新记录")
            id=post(ctx,"  "+title+"  ")
            verify(snapshot(ctx).get(id)==(title,False),"重新查询没有返回刚才新增的任务")

    def completed_deleted():
        with page() as (ctx,p):
            c.change_state(c.row(p,a),True)
            expect(c.row(p,a).get_by_role("button",name="取消完成",exact=True)).to_be_visible() if not c.row(p,a).get_by_role("checkbox").count() else expect(c.row(p,a).get_by_role("checkbox")).to_be_checked()
            c.delete(c.row(p,b))
            expect(c.row(p,b)).to_have_count(0)
            p.reload(wait_until="domcontentloaded")
            c.assert_page(p,{a:(seed[a][0],True)})
            verify(snapshot(ctx)=={a:(seed[a][0],True)},"刷新后的状态或删除结果没有保存")

    def boot():
        with page() as (_,p):
            verify(rt.boot_started,"没有观察到 Spring Boot 启动日志")
            expect(c.rows(p).first).to_be_visible()

    def migrate():
        with page(False) as (ctx,_):
            verify(snapshot(ctx)==seed,"迁移未保留源 SQLite 的 ID、标题和完成状态")

    def mysql_write():
        with page(False) as (ctx,p):
            before=rt.rows()
            id=page_post(ctx,p,unique("迁移后新增"))
            c.change_state(c.row(p,id),True)
            expect(c.row(p,id).get_by_role("button",name="取消完成",exact=True)).to_be_visible() if not c.row(p,id).get_by_role("checkbox").count() else expect(c.row(p,id).get_by_role("checkbox")).to_be_checked()
            c.delete(c.row(p,b))
            expect(c.row(p,b)).to_have_count(0)
            verify(snapshot(ctx)=={k:v for k,v in before.items() if k!=b}|{id:(unique("迁移后新增"),True)},"增、改、删没有正确写入 MySQL")

    def mysql_restart():
        with page(False) as (ctx,_):
            c.api(ctx,"DELETE",f"{TASKS}/{b}",204) if b in rt.rows() else None
            id=post(ctx,unique("跨重启"))
            patch(ctx,id,True)
            before=snapshot(ctx)
        rt.restart()
        with page(False) as (ctx,_):
            verify(snapshot(ctx)==before,"应用重启后的 MySQL 数据改变或被重新初始化")

    nodes={
        16:[("页面和 API 读取测试库中的实际记录",read),("空表返回空列表及友好提示",empty),("中文、布尔状态和 ID 均对应",read)],
        17:[("页面提交与含单引号标题均写入 SQLite",lambda:create(True)),("非法请求不会写库",validation),("重启进程仍可查询同一记录",lambda:retain("create"))],
        18:[("完成与取消分别写入数据库",patch_both),("不存在的 ID 返回 404，其他记录保持原值",other_patch),("重启后完成状态保持",lambda:retain("toggle"))],
        19:[("查询与页面均无目标 ID",lambda:remove(only=True,repeat=False)),("同名任务与其他任务保持，重复删除 404",remove),("重启后删除的记录没有恢复",lambda:retain("remove"))],
        20:[("Spring Boot 启动并提供页面",boot),("SQLite 已有记录与空库的 API 正确",lambda:(read(),empty())),("原生页面能显示数据库记录及状态",read)],
        21:[("页面与接口都能写入新任务",lambda:create(True)),("空值和空格均被拒绝，库内无变动",validation),("可重新查询新任务、ID 与默认状态",requery)],
        22:[("完成、取消时数据与页面同步",lambda:patch_both(True)),
            ("删除目标 ID，不存在的更新和删除均为 404",lambda:remove(only=True)),
            ("执行删除后，剩余记录与原快照逐条一致",remove)],
        24:[("SQLite 旧记录迁入 MySQL 并保留字段",migrate),("新增、完成和删除实际写入 MySQL",mysql_write),("重启不重建测试数据，原记录和新记录一致",mysql_restart)],
        26:[("Vue 显示实际库中的 ID、标题与状态",read),("修改数据库后刷新看到新标题",refreshed),("空表显示「暂无任务」",empty)],
        27:[("Vue 新增一次且数据库有对应记录",create),("页面与 API 都拒绝空标题",lambda:validation(True)),("刷新仍可看到新增任务及原 ID",lambda:create(reload=True))],
        28:[("Vue 双向切换并与数据库对应",lambda:patch_both(True)),("只删除指定的同名任务 ID",lambda:remove(True)),("刷新后完成及删除状态保持",completed_deleted)],
    }
    return nodes[number]
