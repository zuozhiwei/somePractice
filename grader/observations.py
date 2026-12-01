import contextlib
import re

from playwright.sync_api import expect
from runtime import API, verify

@contextlib.contextmanager
def page_at(browser, base):
    context = browser.new_context(accept_downloads=False, viewport={"width":1280,"height":820})
    context.set_default_timeout(2500)
    try:
        page=context.new_page()
        response=page.goto(base, wait_until="domcontentloaded", timeout=4500)
        verify(response is not None and response.ok,"网页入口无法打开，请核对启动方式与入口路径")
        yield context,page
    finally:
        context.close()


def api(context, method, route, status, data=None, headers=None):
    response=context.request.fetch(API+route,method=method,data=data,headers=headers,timeout=4000,max_redirects=0)
    verify(response.status==status,f"{method} {route} 返回 HTTP {response.status}，预期 {status}")
    return response


def array(response):
    try:
        data=response.json()["data"]
        verify(type(data) is list,"列表响应应包含 data 数组")
        return {item["id"]: (item["title"],item["completed"]) for item in data
                if type(item["id"]) is int and type(item["completed"]) is bool},len(data)
    except (ValueError,KeyError,TypeError) as error:
        raise AssertionError("任务响应缺少约定的 id、title 或布尔 completed") from error


def one(response):
    try:
        data=response.json()["data"]
        verify(type(data.get("id")) is int and type(data.get("completed")) is bool,"响应缺少实际 ID 或布尔 completed")
        return data["id"],data["title"],data["completed"]
    except (KeyError,ValueError,TypeError) as error:
        raise AssertionError("响应应为含 id、title 和 completed 的 data 对象") from error


def rows(page):
    return page.get_by_test_id("task-row")


def row(page,id):
    return page.locator('[data-testid="task-row"][data-task-id="'+str(int(id))+'"]')


def snapshot_page(page):
    return rows(page).evaluate_all("""els => els.map(e => ({
        id: e.getAttribute('data-task-id'),
        text: e.textContent.trim(),
        completed: e.querySelector('input[type=checkbox]')?.checked ??
            (e.textContent.includes('取消完成') || (/已完成/.test(e.textContent) && !/未完成/.test(e.textContent)))
    }))""")


def assert_page(page, values):
    expect(rows(page)).to_have_count(len(values),timeout=3200)
    for id,(title,status) in values.items():
        item = row(page,id)
        expect(item).to_contain_text(title,timeout=2100)
        box = item.get_by_role("checkbox")
        if box.count() == 1:
            if status:
                expect(box).to_be_checked()
            else:
                expect(box).not_to_be_checked()
        else:
            state = "已完成|取消完成" if status else "未完成|标记完成"
            expect(item).to_contain_text(re.compile(state))
    actual={int(r["id"]):r["completed"] for r in snapshot_page(page) if (r["id"] or "").isdigit()}
    verify(actual=={id:value[1] for id,value in values.items()},"可见记录的 ID 或完成状态与测试库不一致")
    if not values:
        expect(page.get_by_text("暂无任务",exact=True)).to_be_visible()


def enter_title(page, title, button="添加任务"):
    page.get_by_label("任务标题",exact=True).fill(title)
    page.get_by_role("button",name=button,exact=True).click()


def change_state(target, completed):
    box=target.get_by_role("checkbox")
    if box.count():
        box.set_checked(completed)
    else:
        target.get_by_role("button",name="标记完成" if completed else "取消完成",exact=True).click()


def delete(target):
    target.get_by_role("button",name="删除",exact=True).click()


def shows_empty_error(page):
    expect(page.get_by_test_id("message")).to_contain_text(re.compile("空|必填|输入任务标题"))
