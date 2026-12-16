import { createRouter, createWebHistory } from 'vue-router'
import ChatView from '../views/ChatView.vue'

export default createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    { path: '/', name: 'new-chat', component: ChatView },
    { path: '/chat/:id', name: 'chat', component: ChatView },
  ],
})
