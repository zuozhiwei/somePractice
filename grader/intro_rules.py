"""Static introductory website rules in the same isolated browser used by the worker."""
from contextlib import contextmanager
from urllib.parse import urlsplit

from runtime import verify

WORKS = "这是我的第一个网页作品。"


def intro_rules(number, browser, origin, expected):
    @contextmanager
    def open_page(path="/index.html", width=1280):
        context = browser.new_context(
            java_script_enabled=False, accept_downloads=False,
            viewport={"width": width, "height": 800},
        )
        context.set_default_timeout(2600)
        # Only assets from this run's static root can load. The early lessons use HTML/CSS.
        allowed = urlsplit(origin).netloc
        context.route("**/*", lambda route: route.continue_()
                      if urlsplit(route.request.url).netloc == allowed else route.abort())
        try:
            page = context.new_page()
            response = page.goto(origin + path, wait_until="load", timeout=4500)
            verify(response is not None and response.ok and page.url == origin + path,
                   "网页入口无法打开，请核对文件名和目录")
            yield page
        finally:
            context.close()

    def match_text(page, selector, value):
        element = page.locator(selector).first
        return element.is_visible() and element.inner_text().strip() == value.strip()

    def body():
        with open_page() as page:
            verify(page.locator("body").count()==1,"页面缺少可解析的正文")

    def text(selector,key):
        with open_page() as page:
            verify(match_text(page,selector,expected.get(key,"")), "请核对可见文字与表单填写的预期")

    def loaded_picture(page, require_path=False):
        photo = page.locator('img[src$="images/avatar.jpg"]').first
        if not photo.count() and not require_path:
            photo = page.locator("img").first
        verify(photo.is_visible(), "首页图片没有显示")
        verify(photo.evaluate("image => image.complete && image.naturalWidth > 0"),"图片无法打开，请检查文件名和格式")
        if require_path:
            address = photo.evaluate("image => image.currentSrc")
            verify(address == origin + "/images/avatar.jpg" and page.request.get(address).ok,
                   "需要能从源码包直接访问 images/avatar.jpg")
        return photo

    def image():
        with open_page() as page:
            loaded_picture(page)

    def alt():
        with open_page() as page:
            photo = page.locator('img[src$="images/avatar.jpg"], img').first
            value = (photo.get_attribute("alt") or "").strip() if photo.count() else ""
            verify(bool(value) and value == expected.get("alt","").strip(),"替代文字与预期不一致")

    def relocated():
        with open_page() as page:
            loaded_picture(page,require_path=True)

    def follow(page,label,path):
        link = page.get_by_role("link",name=label,exact=True)
        # The rule measures navigation to a known file within the submitted site.
        verify(link.is_visible() and link.evaluate("link => link.href") == origin + path,
               "请核对「" + label + "」的相对链接")
        with page.expect_navigation(wait_until="load") as navigation:
            link.click()
        verify(navigation.value and navigation.value.ok and page.url==origin+path,"链接目标无法正常打开")

    def enter():
        with open_page() as page:
            follow(page,"我的作品","/works.html")
            verify(page.locator("h1").first.is_visible(),"作品页标题未显示")

    def work_body():
        with open_page("/works.html") as page:
            verify(match_text(page,"h1","我的作品") and page.get_by_text(WORKS,exact=True).is_visible(),
                   "检查作品页标题与约定说明")

    def back():
        with open_page("/works.html") as page:
            follow(page,"返回首页","/index.html")
            title = page.locator("h1").first
            verify(title.is_visible() and title.inner_text().strip(),"返回后首页标题不可见")

    def styles(kind):
        paths = ("/index.html", "/works.html")
        for path in paths:
            with open_page(path) as page:
                if kind == "file":
                    verify(page.evaluate("(url) => [...document.styleSheets].some(s => s.href === url)",origin+"/css/style.css")
                           and page.request.get(origin+"/css/style.css").ok,"两个页面都应成功加载 css/style.css")
                elif kind == "heading":
                    h1 = page.locator("h1").first
                    verify(h1.is_visible() and h1.evaluate("el => getComputedStyle(el).fontSize==='24px' && getComputedStyle(el).color==='rgb(37, 99, 235)'"),
                           "标题应为 24px 与 #2563eb")
                else:
                    p = page.locator("p").first
                    verify(p.is_visible() and p.evaluate("el => getComputedStyle(el).fontSize==='16px' && getComputedStyle(el).lineHeight==='24px'"),
                           "正文应为 16px 与 24px 行高")

    def layout():
        for width in (1280,375):
            with open_page(width=width) as page:
                photo = loaded_picture(page)
                photo_box = photo.bounding_box()
                title = page.locator("h1").first.bounding_box()
                verify(photo_box and title,"图片或文字区域不可见")
                separated = photo_box["x"]+photo_box["width"] <= title["x"]+1 if width==1280 else photo_box["y"]+photo_box["height"] <= title["y"]+1
                verify(separated,"检查电脑图左文右和手机图上文下")

    def visible():
        for width in (1280,375):
            with open_page(width=width) as page:
                photo = loaded_picture(page).bounding_box()
                for el in (page.locator("h1").first, page.locator("p").first, page.get_by_role("link",name="我的作品",exact=True)):
                    box = el.bounding_box()
                    verify(box and box["x"] >= -1 and box["x"]+box["width"] <= width+1, "检查文字、图片或链接是否被裁切")
                    overlap = min(box["x"]+box["width"],photo["x"]+photo["width"])-max(box["x"],photo["x"]) > 1 and min(box["y"]+box["height"],photo["y"]+photo["height"])-max(box["y"],photo["y"]) > 1
                    verify(not overlap,"图片与文字或链接发生重叠")
                follow(page,"我的作品","/works.html")

    def narrow():
        with open_page(width=375) as page:
            verify(page.evaluate("document.documentElement.scrollWidth <= document.documentElement.clientWidth + 1"),
                   "375px 宽度仍有横向滚动，请检查固定宽度和边距")

    return {
        1:[("首页入口可打开",body),("标题可见且匹配预期",lambda:text("h1","heading")),("介绍可见且匹配预期",lambda:text("p","intro"))],
        2:[("首页图片实际加载",image),("替代文字与填写一致",alt),("图片来自当前源码包",relocated)],
        3:[("首页链接进入作品页",enter),("作品页标题与说明正确",work_body),("返回首页并看到标题",back)],
        4:[("两页加载同一份样式表",lambda:styles("file")),("两页标题样式一致",lambda:styles("heading")),("两页正文样式一致",lambda:styles("text"))],
        5:[("桌面与手机排列正确",layout),("内容可见且作品链接可用",visible),("窄屏无横向溢出",narrow)],
    }[number]
