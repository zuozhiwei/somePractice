import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '../store/auth'
import { authApi } from '../api/auth'

const routes = [
  { path: '/', component: () => import('../views/WorkshopHome.vue'), meta: { public: true } },
  { path: '/login', component: () => import('../views/Login.vue'), meta: { guest: true } },
  { path: '/register', component: () => import('../views/Register.vue'), meta: { guest: true } },
  { path: '/forgot-password', component: () => import('../views/ForgotPassword.vue'), meta: { guest: true } },
  { path: '/learn', name:'learn', component: () => import('../views/LearnBoard.vue'),
    beforeEnter: to => {
      if (!('view' in to.query) && !('place' in to.query)) return
      const { view, place, ...query } = to.query
      if (view === 'archive') query.archive = '1'
      if (typeof place === 'string' && /^level:\d+$/.test(place)) query.focus = place.split(':')[1]
      if (typeof place === 'string' && /^hub:\d+$/.test(place)) query.chapter = place.split(':')[1]
      return { name:'learn', query, hash:to.hash, replace:true }
    }
  },
  // Old classroom links enter the same study surface.
  { path: '/level/:id', redirect: to => ({ name:'learn', query:{ ...to.query, lesson:to.params.id }, hash:to.hash }) },
  { path: '/map/:mapId', redirect: to => ({ name:'learn', query:{ chapter:to.params.mapId } }) },
  ...['/garden','/map','/world','/skill-tree'].map(path => ({ path, redirect:'/learn' })),
  { path: '/skill/:id', redirect: to => `/level/${to.params.id}` },
  { path: '/profile', component: () => import('../views/Profile.vue') },
  { path: '/leaderboard', component: () => import('../views/Leaderboard.vue') },
  { path: '/mentorship', component: () => import('../views/Mentorship.vue') },
  { path: '/chat', component: () => import('../views/Chat.vue') },
  { path: '/admin', component: () => import('../views/AdminDashboard.vue'), meta: { staff: true } }
]

const router = createRouter({
  history: createWebHistory(),
  routes,
  scrollBehavior(to, from, savedPosition) {
    // Lesson headings are available after the lesson has loaded and Markdown has rendered.
    if (to.hash === '#task-delivery') return { el:to.hash,top:80 }
    if (to.query.guide === '1' && to.hash && to.name === 'learn') return
    if (savedPosition) return savedPosition
    if (to.hash === '#project-route' || to.hash === '#stages') return { el: to.hash, top: 20 }
    if (to.path !== from.path || to.query.lesson !== from.query.lesson) return { top: 0 }
  }
})

export function afterSignIn(destination) {
  if (typeof destination !== 'string' || !/^\/(?!\/)[^\\]*$/.test(destination)) return '/learn'
  const target = router.resolve(destination)
  return target.matched.length && !target.meta.guest ? target.fullPath : '/learn'
}

router.beforeEach(async (to, from, next) => {
  const authStore = useAuthStore()
  if (to.path === '/' && authStore.token) return next('/learn')
  if (to.meta.public) return next()
  if (to.meta.guest) {
    if (authStore.token) {
      next(afterSignIn(to.query.next))
    } else {
      next()
    }
    return
  }
  if (!authStore.token) {
    next({ path: '/login', query: { next: to.fullPath } })
    return
  }
  if (to.meta.staff) {
    try {
      const token = authStore.token
      const res = await authApi.profile()
      if (authStore.token !== token) return next('/login')
      authStore.setAuth(token, res.data.data)
    } catch {
      return next(authStore.token ? '/learn' : '/login')
    }
    if (!authStore.isTeacher && !authStore.isSuperAdmin) return next('/learn')
  }
  next()
})

export default router
