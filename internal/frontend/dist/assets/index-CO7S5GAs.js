import{cm as p,a6 as r,bX as o,aB as n,c2 as I,Q as E,ah as l,at as N}from"./index-B24KLFuj.js";const v="update:modelValue",_="change",$="input",g=({from:e,replacement:t,scope:a,version:i,ref:c,type:u="API"},d)=>{p(()=>o(d),m=>{m&&r(a,`[${u}] ${e} is about to be deprecated in version ${i}, please use ${t} instead.
For more detail, please visit: ${c}
`)},{immediate:!0})},A=e=>n?window.requestAnimationFrame(e):setTimeout(e,16),h=e=>n?window.cancelAnimationFrame(e):clearTimeout(e),s={prefix:Math.floor(Math.random()*1e4),current:0},b=Symbol("elIdInjection"),T=()=>l()?N(b,s):s,j=e=>{const t=T();!n&&t===s&&r("IdInjection",`Looks like you are using server rendering, you must provide a id provider to ensure the hydration process to be succeed
usage: app.provide(ID_INJECTION_KEY, {
  prefix: number,
  current: number,
})`);const a=I();return E(()=>o(e)||`${a.value}-id-${t.prefix}-${t.current++}`)};export{_ as C,$ as I,v as U,j as a,T as b,h as c,A as r,g as u};
