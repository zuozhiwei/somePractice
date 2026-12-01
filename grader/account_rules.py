"""The classroom fixture supplies its own disposable users and Cookie contexts."""
import contextlib
import re

import bcrypt
from playwright.sync_api import expect

from runtime import API, verify

MISSING=987654321
TASKS="/api/tasks"
AUTH="/api/auth/"
PASSWORD="Study123!"


def account_rules(number,browser,rt,suffix,c):
    alpha="a_"+suffix
    bravo="b_"+suffix
    valid={"username":alpha,"password":PASSWORD}
    uid_a,uid_b=601,602

    if number>=30:
        hashed=bcrypt.hashpw(PASSWORD.encode(),bcrypt.gensalt(rounds=8)).decode()
        for id,name in [(uid_a,alpha),(uid_b,bravo)]:
            rt.exec_db("INSERT INTO users(id,username,password_hash) VALUES(?,?,?)",(id,name,hashed))
    before_owner={114:(uid_a,"甲的练习-"+suffix,False),237:(uid_b,"乙的练习-"+suffix,True)}
    if number==32:
        rt.reset([(114,"练习-"+suffix,False),(237,"预置任务",True)])
    if number==33:
        for id,(owner,title,status) in before_owner.items():
            rt.exec_db("INSERT INTO tasks(id,user_id,title,completed) VALUES(?,?,?,?)",(id,owner,title,int(status)))

    @contextlib.contextmanager
    def context():
        ctx=browser.new_context(accept_downloads=False)
        try:
            yield ctx
        finally:
            ctx.close()

    def json_data(res):
        data=res.json()
        return data.get("data",data)

    def csrf(ctx):
        payload=json_data(c.api(ctx,"GET",AUTH+"csrf",200))
        verify(isinstance(payload.get("token"),str) and bool(payload["token"]) and isinstance(payload.get("headerName"),str),
               "CSRF 接口需要返回 token 和 headerName")
        return {payload["headerName"]:payload["token"]}

    def write(ctx,route,status,data=None,method="POST"):
        return c.api(ctx,method,route,status,data,csrf(ctx))

    def identities(ctx,id,name):
        me=json_data(c.api(ctx,"GET",AUTH+"me",200))
        verify(me.get("id")==id and me.get("username")==name,"同一 Cookie 会话未识别出正确的用户")
        return me

    def login(ctx,name=alpha,id=uid_a):
        write(ctx,AUTH+"login",200,{"username":name,"password":PASSWORD})
        identities(ctx,id,name)

    def user_hash(name):
        return rt.exec_db("SELECT id,password_hash FROM users WHERE username=?",(name,))

    def register_reset():
        rt.exec_db("DELETE FROM users WHERE username=?",(alpha,))

    def register_once(ctx):
        payload=json_data(write(ctx,AUTH+"register",201,valid))
        sql=user_hash(alpha)
        verify(len(sql)==1 and payload=={"id":sql[0][0],"username":alpha},"注册结果应与测试库对应，响应只含编号和账号")
        id,hashed=sql[0]
        if hashed.startswith("{bcrypt}"):
            hashed=hashed.removeprefix("{bcrypt}")
        try:
            match=bcrypt.checkpw(PASSWORD.encode(),hashed.encode())
        except ValueError:
            match=False
        verify(match,"password_hash 不是能匹配课程密码的 BCrypt 摘要")
        return id

    def good_registration():
        register_reset()
        with context() as ctx:
            register_once(ctx)
            c.api(ctx,"GET",AUTH+"me",401) if number>=30 else None

    def duplicate():
        register_reset()
        with context() as ctx:
            register_once(ctx)
            before=user_hash(alpha)
            write(ctx,AUTH+"register",409,valid)
            verify(user_hash(alpha)==before,"重复注册后数量或原摘要发生变化")

    def account_form(page,action):
        label=re.compile("^(账号|用户名)$")
        for form in page.locator("form").all():
            fields=form.get_by_label(label)
            buttons=form.get_by_role("button",name=action,exact=True)
            if fields.count()==1 and buttons.count()==1 and fields.is_visible() and buttons.is_visible():
                return form
        raise AssertionError("页面没有可操作的"+action+"表单和「账号／用户名」「密码」字段")

    def invalid_registration():
        with context() as ctx:
            before=rt.exec_db("SELECT id,username,password_hash FROM users ORDER BY id")
            for name,password in [("abc",PASSWORD),("1stu_a",PASSWORD),("bad_"+suffix,"123"),("bad_"+suffix,"abcdefgh")]:
                write(ctx,AUTH+"register",400,{"username":name,"password":password})
            verify(rt.exec_db("SELECT id,username,password_hash FROM users ORDER BY id")==before,"非法账号或密码仍然新增了用户")
        with c.page_at(browser,rt.front+"/register") as (_,page):
            form=account_form(page,"注册")
            form.get_by_label(re.compile("^(账号|用户名)$")).fill("abc")
            form.get_by_label("密码",exact=True).fill(PASSWORD)
            form.get_by_role("button",name="注册",exact=True).click()
            expect(page.get_by_test_id("message")).to_contain_text(re.compile("账号|用户名|格式|长度"))

    def ui_login(ctx,page,password,status=200):
        form=account_form(page,"登录")
        form.get_by_label(re.compile("^(账号|用户名)$")).fill(alpha)
        form.get_by_label("密码",exact=True).fill(password)
        with page.expect_response(lambda r:r.url.endswith(AUTH+"login") and r.request.method=="POST",timeout=5000) as pend:
            form.get_by_role("button",name="登录",exact=True).click()
        verify(pend.value.status==status,"登录返回状态不正确")
        if status==200:
            identities(ctx,uid_a,alpha)
            expect(page.get_by_text(alpha,exact=True).first).to_be_visible()
        else:
            c.api(ctx,"GET",AUTH+"me",401)
            expect(page.get_by_test_id("message")).to_contain_text(re.compile("密码|凭据|账号"))

    def from_ui(password=PASSWORD,status=200,refresh=False):
        with c.page_at(browser,rt.front) as (ctx,page):
            ui_login(ctx,page,password,status)
            if refresh:
                page.reload(wait_until="domcontentloaded")
                identities(ctx,uid_a,alpha)
                expect(page.get_by_text(alpha,exact=True).first).to_be_visible()

    def log_out(via_ui=False):
        with c.page_at(browser,rt.front) as (ctx,page):
            ui_login(ctx,page,PASSWORD)
            old=[cookie for cookie in ctx.cookies() if cookie["name"] in ("JSESSIONID","SESSION")]
            verify(bool(old),"没有观察到服务器会话 Cookie")
            with page.expect_response(lambda r:r.url.endswith(AUTH+"logout"),timeout=5000) as resp:
                page.get_by_role("button",name=re.compile("^(退出登录|退出)$")).click()
            verify(resp.value.status==204,"退出接口需要返回 204")
            page.reload(wait_until="domcontentloaded")
            c.api(ctx,"GET",AUTH+"me",401)
            expect(page.get_by_role("button",name="登录",exact=True)).to_be_visible()
            if not via_ui:
                with context() as previous:
                    previous.add_cookies(old)
                    c.api(previous,"GET",AUTH+"session-check",401)
                    c.api(previous,"GET",AUTH+"me",401)

    def relogin():
        with context() as ctx:
            login(ctx)
            c.api(ctx,"GET",AUTH+"session-check",200)
            write(ctx,AUTH+"logout",204)
            c.api(ctx,"GET",AUTH+"me",401)
            login(ctx)

    def anonymous_read():
        with c.page_at(browser,rt.front) as (ctx,page):
            denied=c.api(ctx,"GET",TASKS,401)
            verify("预置任务" not in denied.text(),"未登录响应含任务正文")
            expect(c.rows(page)).to_have_count(0)
            expect(page.get_by_role("button",name="登录",exact=True)).to_be_visible()

    def anonymous_write():
        with context() as ctx:
            before=rt.rows()
            write(ctx,TASKS,401,{"title":"匿名练习-"+suffix})
            write(ctx,TASKS+"/114",401,{"completed":True},method="PATCH")
            write(ctx,TASKS+"/114",401,method="DELETE")
            verify(rt.rows()==before,"未登录写请求改变了任务库")

    def owned_rows():
        return {id:(user,title,bool(state)) for id,user,title,state in
                rt.exec_db("SELECT id,user_id,title,completed FROM tasks")}

    def authorized_flow():
        with c.page_at(browser,rt.front) as (ctx,page):
            ui_login(ctx,page,PASSWORD)
            before=rt.rows()
            title="登录后验收-"+suffix
            with page.expect_response(lambda r:r.url.endswith(TASKS) and r.request.method=="POST",timeout=5000) as add:
                c.enter_title(page,title)
            verify(add.value.status==201,"登录后网页无法新增任务")
            id,_,state=c.one(add.value)
            verify(not state and rt.rows()[id]==(title,False),"新增未真实写库")
            expect(c.row(page,id)).to_be_visible()
            c.change_state(c.row(page,id),True)
            expect(c.row(page,id)).to_be_visible()
            c.assert_page(page,{**before,id:(title,True)})
            c.delete(c.row(page,id))
            expect(c.row(page,id)).to_have_count(0)
            listed,count=c.array(c.api(ctx,"GET",TASKS,200))
            verify(listed==before and len(before)==count and rt.rows()==before,"登录后的完整流程改变了其他记录")

    def owner_lists():
        for user,id,task in [(alpha,uid_a,114),(bravo,uid_b,237)]:
            with c.page_at(browser,rt.front) as (ctx,page):
                form=account_form(page,"登录")
                form.get_by_label(re.compile("^(账号|用户名)$")).fill(user)
                form.get_by_label("密码",exact=True).fill(PASSWORD)
                form.get_by_role("button",name="登录",exact=True).click()
                expect(page.get_by_text(user,exact=True).first).to_be_visible()
                identities(ctx,id,user)
                _,title,completed=before_owner[task]
                values,count=c.array(c.api(ctx,"GET",TASKS,200))
                expected={task:(title,completed)}
                verify(count==1 and values==expected,"接口需要只返回当前用户记录")
                c.assert_page(page,expected)

    def owner_create():
        with context() as ctx:
            login(ctx)
            res=write(ctx,TASKS,201,{"title":"属于甲-"+suffix})
            id,_,_=c.one(res)
            verify(owned_rows().get(id,(None,))[0]==uid_a,"新增记录没有绑定登录用户")
            data={"title":"归属验证-"+suffix,"user_id":uid_b}
            attempt=ctx.request.fetch(API+TASKS,method="POST",data=data,headers=csrf(ctx),timeout=4500,max_redirects=0)
            if attempt.status==201:
                other_id,_,_=c.one(attempt)
                verify(owned_rows().get(other_id,(None,))[0]==uid_a,"由请求体指定了其他用户的归属")
            else:
                verify(attempt.status in (400,403,422),"请求体包含归属时应明确拒绝或忽略")
                verify(all(values[1]!=data["title"] for values in owned_rows().values()),"返回拒绝后仍写入任务")

    def owner_update():
        with context() as ctx:
            login(ctx)
            before=owned_rows()
            for id in (237,MISSING):
                write(ctx,f"{TASKS}/{id}",404,{"completed":False},method="PATCH")
                write(ctx,f"{TASKS}/{id}",404,method="DELETE")
            verify(owned_rows()==before,"对非本人或不存在 ID 的操作改变了测试数据")
            write(ctx,TASKS+"/114",200,{"completed":True},method="PATCH")
            verify(owned_rows()[114][2] and owned_rows()[237]==before[237],"自己的任务不能修改或他人的数据发生变化")

    items={
        29:[("注册返回 201 并正确编码密码",good_registration),("重复注册返回 409，摘要保持",duplicate),("拒绝不合规则账号或密码并显示反馈",invalid_registration)],
        30:[("正确凭据通过页面登录并获得 Cookie 会话",from_ui),("错误密码返回 401 且页面提示",lambda:from_ui("Bad12345!",401)),
            ("刷新后服务器仍识别同一用户",lambda:from_ui(refresh=True))],
        31:[("退出后界面回到未登录且刷新保持",lambda:log_out(via_ui=True)),("退出前的服务器会话已失效",log_out),("退出后可以重新登录",relogin)],
        32:[("匿名客户端无法读取清单",anonymous_read),("匿名写操作返回 401 且未改库",anonymous_write),("登录后业务和数据库仍一致",authorized_flow)],
        33:[("两位登录用户分别看到自己的任务",owner_lists),("新增归属绑定当前登录用户",owner_create),("其他用户记录不可修改或删除",owner_update)],
    }
    return items[number]
