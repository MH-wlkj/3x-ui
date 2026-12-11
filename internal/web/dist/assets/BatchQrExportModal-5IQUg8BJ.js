import{a as e}from"./rolldown-runtime-CNC7AqOf.js";import{D as t,G as n,Z as r,_ as i,a,f as o,g as s,n as c,o as l,ot as u,t as d,v as f}from"./vendor-antd-BBmsooQb.js";import{ea as p}from"./vendor-DtR0fzYA.js";import{D as m,p as h}from"./vendor-icons-D5ZdYuAk.js";import{o as g}from"./utils-d3te0tzu.js";import{t as _}from"./vendor-i18next-DujnKWBA.js";import{t as v}from"./vendor-react-DiK4U9sA.js";import{n as y}from"./png-EjNwzkPM.js";var b=e(p(),1),x=v();function S(e){return e.replace(/&/g,`&amp;`).replace(/</g,`&lt;`).replace(/>/g,`&gt;`).replace(/"/g,`&quot;`)}function C(e){let t=e.indexOf(`://`);return t===-1?``:e.slice(0,t)}function w({open:e,emails:p,clients:v,onOpenChange:w}){let{t:T}=_(),[E,D]=i.useMessage(),[O,k]=(0,b.useState)([]),[A,j]=(0,b.useState)(!1),[M,N]=(0,b.useState)(!1),P=(0,b.useRef)(new Map),F=(0,b.useMemo)(()=>new Map(v.map(e=>[e.email,e])),[v]);(0,b.useEffect)(()=>{if(!e||p.length===0){k([]);return}let t=!1;j(!0);let n=p.map(e=>({key:e,email:e,subId:F.get(e)?.subId??``,links:[],loading:!0}));return k(n),(async()=>{let e=await Promise.allSettled(p.map(async e=>{let t=await g.get(`/panel/api/clients/links/${encodeURIComponent(e)}`);if(!t?.success||!Array.isArray(t.obj))throw Error(t?.msg??`Failed to fetch links`);return{email:e,links:t.obj}}));if(t)return;let n=p.map((t,n)=>{let r=e[n];return r.status===`fulfilled`?{key:t,email:t,subId:F.get(t)?.subId??``,links:r.value.links,loading:!1}:{key:t,email:t,subId:F.get(t)?.subId??``,links:[],loading:!1,error:r.reason?.message??T(`somethingWentWrong`)}});k(n),j(!1)})(),()=>{t=!0}},[e,p,F,T]);let I=(0,b.useMemo)(()=>O.flatMap(e=>e.links).join(`
`),[O]),L=(0,b.useCallback)((e,t)=>{t?P.current.set(e,t):P.current.delete(e)},[]);async function R(e,t){try{await navigator.clipboard.writeText(e),E.success(t||T(`copied`))}catch{E.error(T(`somethingWentWrong`))}}async function z(){N(!0);try{let e=new Map;for(let t of O){if(t.links.length===0)continue;let n=P.current.get(t.email);if(!n)continue;let r=n.querySelector(`svg`);if(!r)continue;let i=await y(r.cloneNode(!0),t.email,200);i&&e.set(t.email,i)}let t=new Date().toISOString().replace(/[:.]/g,`-`).slice(0,19),n=O.map(t=>{let n=e.has(t.email)?`<img src="${e.get(t.email)}" alt="QR" width="120" height="120" style="display:block;margin:4px auto" />`:``,r=t.links.map(e=>`<tr class="link-row">
                <td class="proto-tag">${S(C(e))}</td>
                <td><code>${S(e)}</code></td>
              </tr>`).join(`
`),i=t.subId?`<span class="sub-id">${S(t.subId)}</span>`:``;return`<tr>
            <td class="email-cell">
              <strong>${S(t.email)}</strong>
              ${i}
            </td>
            <td class="qr-cell">${n}</td>
            <td class="links-cell">
              <table class="inner-table">${r}</table>
            </td>
          </tr>`}).join(`
`),r=`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>Batch QR Export - ${t}</title>
<style>
  * { box-sizing: border-box; margin: 0; padding: 0; }
  body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; padding: 24px; background: #f5f5f5; color: #333; }
  h1 { font-size: 20px; margin-bottom: 16px; color: #1677ff; }
  .meta { font-size: 13px; color: #888; margin-bottom: 20px; }
  table { width: 100%; border-collapse: collapse; background: #fff; border-radius: 8px; overflow: hidden; box-shadow: 0 1px 4px rgba(0,0,0,0.08); }
  th { background: #fafafa; padding: 10px 14px; text-align: left; font-weight: 600; font-size: 13px; border-bottom: 2px solid #e8e8e8; }
  td { padding: 12px 14px; border-bottom: 1px solid #f0f0f0; vertical-align: top; }
  tr:last-child td { border-bottom: none; }
  .email-cell { min-width: 160px; }
  .email-cell strong { font-size: 14px; }
  .sub-id { display: inline-block; margin-top: 4px; font-size: 11px; color: #888; background: #f0f0f0; padding: 1px 6px; border-radius: 3px; }
  .qr-cell { width: 140px; text-align: center; }
  .links-cell { }
  .inner-table { width: 100%; border-collapse: collapse; background: transparent; box-shadow: none; }
  .inner-table td { padding: 4px 8px; border: none; font-size: 12px; }
  .inner-table tr:not(:last-child) td { border-bottom: 1px dashed #eee; }
  .proto-tag { width: 80px; color: #1677ff; font-weight: 600; font-size: 11px; text-transform: uppercase; }
  code { word-break: break-all; font-size: 11px; color: #555; }
  @media print { body { padding: 8px; background: #fff; } table { box-shadow: none; } }
</style>
</head>
<body>
<h1>📋 Batch QR Export</h1>
<div class="meta">Exported: ${t} • ${O.length} clients • ${O.reduce((e,t)=>e+t.links.length,0)} links</div>
<table>
<thead><tr>
  <th>${S(T(`pages.clients.client`))}</th>
  <th>QR Code</th>
  <th>${S(T(`pages.clients.links`))}</th>
</tr></thead>
<tbody>
${n}
</tbody>
</table>
</body>
</html>`,i=new Blob([r],{type:`text/html;charset=utf-8`}),a=URL.createObjectURL(i),o=document.createElement(`a`);o.href=a,o.download=`batch-qr-export-${t}.html`,document.body.appendChild(o),o.click(),o.remove(),URL.revokeObjectURL(a),E.success(T(`pages.clients.batchQrExported`))}catch{E.error(T(`somethingWentWrong`))}finally{N(!1)}}async function B(){N(!0);try{let e=new Map;for(let t of O){if(t.links.length===0)continue;let n=P.current.get(t.email);if(!n)continue;let r=n.querySelector(`svg`);if(!r)continue;let i=await y(r.cloneNode(!0),t.email,150);i&&e.set(t.email,i)}let t=new Date().toISOString().replace(/[:.]/g,`-`).slice(0,19),n=`<html xmlns:o="urn:schemas-microsoft-com:office:office"
 xmlns:x="urn:schemas-microsoft-com:office:excel"
 xmlns="http://www.w3.org/TR/REC-html40">
<head><meta charset="UTF-8">
<!--[if gte mso 9]><xml><x:ExcelWorkbook><x:ExcelWorksheets><x:ExcelWorksheet>
<x:Name>Export</x:Name><x:WorksheetOptions><x:DisplayGridlines/></x:WorksheetOptions>
</x:ExcelWorksheet></x:ExcelWorksheets></x:ExcelWorkbook></xml><![endif]-->
<style>
th { background:#4472c4; color:#fff; padding:10px 12px; font-size:13px; border:1px solid #4472c4; }
td { padding:8px; border:1px solid #ccc; vertical-align:top; }
</style>
</head><body>
<table>
<thead><tr>
  <th>名字</th>
  <th>链接</th>
  <th>二维码</th>
</tr></thead>
<tbody>
${O.filter(e=>e.links.length>0).map(t=>{let n=t.links.join(`
`),r=e.has(t.email)?`<img src="${e.get(t.email)}" alt="QR" width="100" height="100" />`:``;return`<tr>
            <td style="padding:8px;border:1px solid #ccc;vertical-align:top;white-space:nowrap">${S(t.email)}</td>
            <td style="padding:8px;border:1px solid #ccc;vertical-align:top;word-break:break-all;font-size:11px">${S(n)}</td>
            <td style="padding:8px;border:1px solid #ccc;text-align:center;vertical-align:middle">${r}</td>
          </tr>`}).join(`
`)}
</tbody>
</table>
</body></html>`,r=new Blob([n],{type:`application/vnd.ms-excel;charset=utf-8`}),i=URL.createObjectURL(r),a=document.createElement(`a`);a.href=i,a.download=`batch-links-${t}.xls`,document.body.appendChild(a),a.click(),a.remove(),URL.revokeObjectURL(i),E.success(T(`pages.clients.batchQrExported`))}catch{E.error(T(`somethingWentWrong`))}finally{N(!1)}}let V=(0,b.useMemo)(()=>[{title:T(`pages.clients.client`),dataIndex:`email`,key:`email`,width:180,ellipsis:!0,render:(e,t)=>(0,x.jsxs)(`div`,{children:[(0,x.jsx)(`div`,{style:{fontWeight:500},children:t.email}),t.subId&&(0,x.jsx)(d.Text,{type:`secondary`,style:{fontSize:11,fontFamily:`monospace`},ellipsis:!0,children:t.subId})]})},{title:T(`pages.clients.links`),key:`links`,ellipsis:!0,render:(e,t)=>t.loading?(0,x.jsx)(f,{size:`small`}):t.error?(0,x.jsx)(d.Text,{type:`danger`,children:t.error}):t.links.length===0?(0,x.jsx)(d.Text,{type:`secondary`,children:`—`}):(0,x.jsx)(`div`,{style:{display:`flex`,flexDirection:`column`,gap:2},children:t.links.map((e,t)=>{let n=C(e);return(0,x.jsx)(r,{title:e,placement:`topLeft`,children:(0,x.jsxs)(`div`,{style:{display:`flex`,alignItems:`center`,gap:4},children:[n&&(0,x.jsx)(a,{color:`blue`,style:{margin:0,fontSize:10,lineHeight:`16px`,flexShrink:0},children:n}),(0,x.jsx)(d.Text,{copyable:{text:e},style:{fontSize:12,fontFamily:`monospace`},ellipsis:!0,children:e})]})},t)})})},{title:(0,x.jsx)(m,{}),key:`qr`,width:100,align:`center`,render:(e,t)=>{if(t.loading||t.error||t.links.length===0)return null;let n=t.links[0];return(0,x.jsx)(`div`,{ref:e=>L(t.email,e),style:{display:`flex`,justifyContent:`center`},children:(0,x.jsx)(o,{value:n,size:80,type:`svg`,bordered:!1,color:`#000000`,bgColor:`#ffffff`})})}}],[T,L]),H=O.some(e=>e.links.length>0),U=O.length>0;return(0,x.jsxs)(x.Fragment,{children:[D,(0,x.jsx)(s,{open:e,title:T(`pages.clients.batchQrTitle`,{count:O.length}),width:900,footer:(0,x.jsxs)(`div`,{style:{display:`flex`,justifyContent:`space-between`},children:[(0,x.jsx)(n,{onClick:()=>w(!1),children:T(`close`)}),(0,x.jsxs)(`div`,{style:{display:`flex`,gap:8},children:[(0,x.jsx)(n,{icon:(0,x.jsx)(c,{}),disabled:!H,onClick:()=>R(I,T(`copied`)),children:T(`pages.clients.batchQrCopyLinks`)}),(0,x.jsx)(n,{icon:(0,x.jsx)(t,{}),disabled:!H,loading:M,onClick:B,children:T(`pages.clients.batchQrExportXlsx`)}),(0,x.jsx)(n,{type:`primary`,icon:(0,x.jsx)(h,{}),disabled:!H,onClick:z,children:T(`pages.clients.batchQrExportHtml`)})]})]}),onCancel:()=>w(!1),children:(0,x.jsxs)(f,{spinning:A,tip:T(`loading`),children:[A&&O.length===0&&(0,x.jsx)(`div`,{style:{padding:40,textAlign:`center`}}),!A&&O.length>0&&!H&&(0,x.jsx)(u,{type:`info`,showIcon:!0,message:T(`pages.clients.batchQrEmptyLinks`),style:{marginBottom:12}}),!A&&O.length===0&&(0,x.jsx)(u,{type:`info`,showIcon:!0,message:T(`pages.clients.batchQrEmptySelection`),style:{marginBottom:12}}),U&&(0,x.jsx)(l,{dataSource:O,columns:V,size:`small`,pagination:!1,scroll:{y:400},locale:{emptyText:T(`noData`)}})]})})]})}export{w as default};
//# sourceMappingURL=BatchQrExportModal-5IQUg8BJ.js.map