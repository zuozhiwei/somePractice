"""Visible checks for the published 4 + 3 + 3 rubric. One container per run."""
import contextlib
from pymysql import Error as MySQLError
import observations as observation
from api_rules import hello_rules, task_rules, vue_rules
from account_rules import account_rules
from intro_rules import intro_rules
from observations import (page_at, rows, snapshot_page, enter_title, change_state, delete, shows_empty_error)
import json
import os
import sqlite3
from pathlib import Path

from playwright.sync_api import sync_playwright, expect, Error as BrowserError

from runtime import (API, WORK, STUDENT, TITLE_A, TITLE_B, Runtime, SetupError, EnvironmentBlocked,
                     required, run_student, static_root, unpack, verify)

MISSING = 987654321
RULES = "course-linux-dec2026"
SEEDS = [(114, TITLE_A, False), (237, TITLE_B, True), (419, "检查作品C", False)]


def nodes_for(number, root, expected, browser, suffix):
    rt = Runtime(root, number)
    unique = lambda title: title + "-" + suffix
    fixture = [(114, unique(TITLE_A), False), (237, unique(TITLE_B), True)]
    with contextlib.ExitStack() as stack:
        stack.callback(rt.close)
        if number <= 5:
            rt.front = stack.enter_context(static_root(root))
            return apply_nodes(intro_rules(number,browser,rt.front,expected))
        if number <= 11:
            front = root / "frontend" if (root / "frontend").is_dir() else root
            rt.front = stack.enter_context(static_root(front))
            return apply_nodes(static_rules(number, browser, rt.front))
        if number == 12:
            return apply_nodes(java_rules(root, expected))
        if number == 15:
            return apply_nodes(sqlite_rules(root))
        if number == 23:
            return apply_nodes(mysql_rules(rt, root))

        if number in range(16, 23):
            rt.seed_sqlite(False)
            rt.reset(fixture)
        if number == 24:
            rt.seed_sqlite(False)
            rt.reset(fixture)
        if number == 24 or number >= 26:
            rt.seed_mysql()
            rt.table()
            if number == 24:
                rt.reset([])
                script = root / "database" / "migrate.sh"
                if not script.is_file():
                    raise EnvironmentBlocked("当前迁移步骤需教师运行。可使用课程约定的 database/migrate.sh 在隔离库重试")
                run_student(["/bin/sh", str(script)], root, "执行迁移", rt.env)
        if number != 25:
            rt.build_java()
            rt.start_java()
        if number >= 25:
            rt.start_vue()

        if number in (13,14):
            rules = hello_rules(number,browser,rt.front,observation)
        elif number == 25:
            rules = vue_rules(browser,rt,observation)
        elif number >= 29:
            rules = account_rules(number,browser,rt,suffix,observation)
        else:
            rules = task_rules(number,browser,rt,fixture,unique,observation)
        return apply_nodes(rules)


def result(status, evidence):
    return {"status": status,"evidence": evidence}


def apply_nodes(cases):
    outputs = []
    for description, check in cases:
        try:
            check()
        except EnvironmentBlocked as error:
            outputs.append(result("ENVIRONMENT_BLOCKED",str(error)))
        except SetupError as error:
            outputs.append(result("FAILED",str(error)))
            outputs.extend(result("PREREQUISITE_BLOCKED","请先修正当前版本的启动或文件问题")
                           for _ in range(len(cases)-len(outputs)))
            break
        except AssertionError as error:
            explanation = str(error)
            # Playwright's assertion bodies can contain page content. Keep only curated messages.
            evidence = explanation if explanation and len(explanation)<240 and "\n" not in explanation else description
            outputs.append(result("FAILED",evidence))
        except (ValueError, KeyError, sqlite3.Error, MySQLError) as error:
            outputs.append(result("FAILED",description + "。请核对返回字段、数据库结构及连接配置"))
        except BrowserError:
            outputs.append(result("FAILED",description + "。请检查页面控件、服务响应和启动日志"))
        else:
            outputs.append(result("PASSED",description))
    return outputs


def static_rules(number, browser, front):
    def node(callback):
        def run():
            with page_at(browser,front) as (context,page):
                callback(context,page)
        return run

    def display(page, title):
        enter_title(page,title,"显示内容")
        expect(page.get_by_test_id("result")).to_have_text(title)

    def add(page, titles):
        for index,title in enumerate(titles):
            enter_title(page,title)
            expect(rows(page)).to_have_count(index+1)
            expect(rows(page).nth(index)).to_contain_text(title)

    def block(page, title):
        enter_title(page,title)
        expect(rows(page)).to_have_count(0)
        shows_empty_error(page)

    def status(page, expected):
        verify([r["completed"] for r in snapshot_page(page)]==expected,"检查每行的已完成或未完成状态")

    def toggle(page):
        add(page,[TITLE_A])
        change_state(rows(page).first,True)
        status(page,[True])
        change_state(rows(page).first,False)
        status(page,[False])

    def other(page):
        add(page,[TITLE_A,TITLE_B])
        change_state(rows(page).nth(1),True)
        status(page,[False,True])

    def remove(page, same, completed, only_target=False):
        add(page,[TITLE_A,TITLE_A] if same else [TITLE_A,TITLE_B,"任务C"])
        if completed:
            change_state(rows(page).first,True)
        before=snapshot_page(page)
        ids=[r["id"] for r in before]
        verify(all(ids) and len(set(ids))==len(ids),"每行应有独立的 data-task-id")
        delete(rows(page).nth(1))
        expect(rows(page)).to_have_count(len(before)-1)
        after=snapshot_page(page)
        verify(not any(r["id"]==ids[1] for r in after),"删除后仍有被选中的 ID")
        if not only_target:
            verify(after==before[:1]+before[2:],"删除影响了其他记录或同名任务")

    def persist(context,page, action):
        add(page,[TITLE_A,TITLE_B])
        if action=="complete":
            change_state(rows(page).first,True)
        if action=="delete":
            delete(rows(page).first)
            expect(rows(page)).to_have_count(1)
        before=snapshot_page(page)
        verify(all(r["id"] for r in before),"持久化需要保留任务 ID")
        page.reload(wait_until="domcontentloaded")
        expect(rows(page)).to_have_count(len(before))
        verify(snapshot_page(page)==before,"刷新后记录或完成状态发生变化")
        page.close()
        same_origin=context.new_page()
        same_origin.goto(front,wait_until="domcontentloaded")
        expect(rows(same_origin)).to_have_count(len(before))
        verify(snapshot_page(same_origin)==before,"同一站点重新打开后没有恢复原记录")

    variants = {
        6:[("首次显示输入",lambda _,p:display(p,TITLE_A)),
           ("独立页面显示不同输入",lambda _,p:display(p,TITLE_B)),
           ("第二次输入替换第一次结果",lambda _,p:(display(p,TITLE_A),display(p,TITLE_B)))],
        7:[("第一条准确出现",lambda _,p:add(p,[TITLE_A])),
           ("连续添加两条并保留第一条",lambda _,p:add(p,[TITLE_A,TITLE_B])),
           ("三条按顺序出现且保留同名",lambda _,p:add(p,[TITLE_A,TITLE_B,TITLE_A]))],
        8:[("阻止空内容并显示反馈",lambda _,p:block(p,"")),
           ("阻止纯空格并显示反馈",lambda _,p:block(p,"   ")),
           ("录入的标题去掉了首尾空格",lambda _,p:(enter_title(p,"  "+TITLE_B+"  "),
               expect(rows(p)).to_have_count(1),expect(rows(p).first).to_contain_text(TITLE_B),
               verify(bool(rows(p).first.get_by_text(TITLE_B,exact=True).count()),"检查去空格后的标题内容")))],
        9:[("默认未完成",lambda _,p:(add(p,[TITLE_A]),status(p,[False]))),
           ("完成及取消均生效",lambda _,p:toggle(p)),
           ("只改变选中的任务状态",lambda _,p:other(p))],
        10:[("删除了目标 ID",lambda _,p:remove(p,False,False,True)),
            ("保留其他记录的 ID、标题及状态",lambda _,p:remove(p,False,True)),
            ("同名任务可按不同 ID 删除",lambda _,p:remove(p,True,False))],
        11:[("刷新和重新打开后保留标题与 ID",lambda c,p:persist(c,p,"add")),
            ("刷新和重新打开后保留完成状态",lambda c,p:persist(c,p,"complete")),
            ("刷新和重新打开后已删任务未恢复", lambda c,p:persist(c,p,"delete"))],
    }
    return [(label,node(fn)) for label,fn in variants[number]]


def java_rules(root, expected):
    output=b""

    def run():
        nonlocal output
        required(root/"pom.xml")
        src=required(root/"src/main/java/course/Main.java")
        classes = root/"course-check-classes"
        classes.mkdir()
        os.chown(classes,STUDENT,STUDENT)
        run_student(["javac","-encoding","UTF-8","-d",str(classes),str(src)],root,"Java 编译",timeout=25)
        output=run_student(["java","-cp",str(classes),"course.Main"],root,"Java 运行",timeout=10)

    def lines():
        try:
            text=output.decode("utf-8")
        except UnicodeDecodeError as error:
            raise AssertionError("程序输出并非 UTF-8，请核对编码") from error
        return [line.strip() for line in text.splitlines() if not line.startswith("Picked up JAVA_TOOL_OPTIONS:")]

    def text_matches():
        name=expected.get("javaName","").strip()
        wanted=[name, "姓名："+name, "姓名: "+name, "我是"+name]
        data=lines()
        verify(len(data)>=2 and data[0] in wanted and data[1].replace(" ","")=="任务：学习Java","输出顺序应为填写的姓名、任务：学习Java")

    def chinese():
        text="\n".join(lines())
        verify("\ufffd" not in text and expected.get("javaName","") in text and "学习Java" in text,"没有读到完整的姓名和中文任务")

    return [("Java 编译及进程退出码 0",run),("两行输出和预期文字相同",text_matches),("UTF-8 中文完整",chinese)]


def sqlite_rules(root):
    def create():
        sql=required(root/"database/sqlite-init.sql").read_text(encoding="utf-8-sig")
        allowed=set(getattr(sqlite3,key) for key in ("SQLITE_CREATE_TABLE","SQLITE_CREATE_INDEX","SQLITE_INSERT","SQLITE_READ",
                                                   "SQLITE_UPDATE","SQLITE_SELECT","SQLITE_TRANSACTION","SQLITE_FUNCTION"))
        with contextlib.closing(sqlite3.connect(WORK/"schema.sqlite")) as db, db:
            db.set_authorizer(lambda action,*_:sqlite3.SQLITE_OK if action in allowed else sqlite3.SQLITE_DENY)
            db.set_progress_handler(lambda:1,400000)
            try:
                db.executescript(sql)
            except sqlite3.Error as error:
                raise SetupError("SQLite 初始化 SQL 无法在空测试库执行") from error
            verify(db.execute("SELECT name FROM sqlite_master WHERE type='table' AND name='tasks'").fetchone(),"脚本没有建立 tasks 表")

    def columns():
        with contextlib.closing(sqlite3.connect(WORK/"schema.sqlite")) as db, db:
            info={r[1]:r for r in db.execute("PRAGMA table_info(tasks)")}
        verify(info.get("id",(None,)*6)[5]==1 and info["id"][2].upper()=="INTEGER" and
               info.get("title",(None,)*6)[3]==1 and info["title"][2].upper()=="TEXT" and
               info.get("completed",(None,)*6)[3]==1 and str(info["completed"][4]).strip("()'")=="0",
               "按约定设置 INTEGER 主键、非空标题和 completed 默认 0")

    def seeds():
        with contextlib.closing(sqlite3.connect(WORK/"schema.sqlite")) as db, db:
            verify(set(db.execute("SELECT title,completed FROM tasks"))=={(TITLE_A,0),(TITLE_B,1)},"缺少对应的中文种子与 0/1 状态")

    return [("脚本在空 SQLite 中建立 tasks",create),("主键、非空和默认值正确",columns),("两条中文数据及状态正确",seeds)]


def mysql_rules(rt, root):
    def connect():
        rt.seed_mysql()
        verify(rt.exec_db("SELECT DATABASE()")==(("course_check",),) and rt.exec_db("SELECT 1")==((1,),),"不能连接指定测试库")

    def columns():
        from pymysql import connect
        from pymysql.constants import CLIENT
        sql=required(root/"database/mysql-init.sql").read_text(encoding="utf-8-sig")
        with connect(host="127.0.0.1",port=3306,user="course",password=rt.env["COURSE_DB_PASSWORD"],database="course_check",
                     client_flag=CLIENT.MULTI_STATEMENTS,local_infile=False,autocommit=True,charset="utf8mb4",read_timeout=4) as client:
            with client.cursor() as cursor:
                cursor.execute(sql)
                while cursor.nextset():
                    pass
        info={r[0]:r[1:] for r in rt.exec_db("""SELECT COLUMN_NAME,COLUMN_KEY,IS_NULLABLE,COLUMN_DEFAULT,EXTRA,CHARACTER_MAXIMUM_LENGTH
            FROM information_schema.COLUMNS WHERE TABLE_SCHEMA='course_check' AND TABLE_NAME='tasks'""")}
        id_row,title,completed=[info.get(key,("",)*5) for key in ("id","title","completed")]
        verify(id_row[0]=="PRI" and "auto_increment" in id_row[3] and title[1]=="NO" and int(title[4] or 0)>=100
               and completed[1]=="NO" and str(completed[2])=="0", "检查 tasks 的自增主键、标题容量和完成状态默认值")

    return [("独立连接分配的 MySQL 测试库",connect),("MySQL 表结构与主键默认值符合约定",columns),
            ("SQL 查到两条中文种子及准确状态",lambda:verify(set(rt.rows().values())=={(TITLE_A,False),(TITLE_B,True)},"核对两条种子标题和状态"))]


def grade(job, archive=Path("/input/submission.zip")):
    try:
        source=unpack(archive, html=job.get("html") is True and job["number"]==1)
        number=job["number"]
        if number in (12,15,23):
            outcomes=nodes_for(number,source,job["expected"],None,job["id"][:8])
        else:
            with sync_playwright() as playwright:
                try:
                    browser=playwright.chromium.launch(args=["--disable-dev-shm-usage"])
                except BrowserError as error:
                    raise EnvironmentBlocked("课程浏览器运行时不可用") from error
                try:
                    outcomes=nodes_for(number,source,job["expected"],browser,job["id"][:8])
                finally:
                    browser.close()
    except SetupError as error:
        outcomes=[result("FAILED",str(error)),*[result("PREREQUISITE_BLOCKED","构建或启动通过后可继续") for _ in range(2)]]
    except EnvironmentBlocked as error:
        outcomes=[result("ENVIRONMENT_BLOCKED",str(error)) for _ in range(3)]
    except Exception:
        outcomes=[result("ENVIRONMENT_BLOCKED","验收运行异常，请重试或转教师确认") for _ in range(3)]
    return {"nodes":outcomes,"environment":RULES}


if __name__=="__main__":
    print(json.dumps(grade(json.loads(os.environ["COURSE_JOB"])),ensure_ascii=False))
