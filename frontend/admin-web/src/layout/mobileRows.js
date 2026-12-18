// Element Plus renders column headers separately from the scrolling body.
// Reuse the translated labels on narrow cards, including after column edits.
export function observeRows (root) {
  let frame
  const label = () => {
    if (window.innerWidth > 690) return
    for(const table of root.querySelectorAll('.list-body .el-table,.relay-table')) {
      const headers = [...table.querySelectorAll('.el-table__header-wrapper th')]
      const titles=headers.map(h=>{
        const plain=h.cloneNode(true)
        plain.querySelectorAll('button,[aria-hidden="true"]').forEach(el=>el.remove())
        return plain.textContent.trim()
      })
      for(const row of table.querySelectorAll('.el-table__body tr')){
        Array.from(row.cells).forEach((td,i)=>{
          if(titles[i] && td.colSpan===1)td.dataset.title=titles[i]
          else delete td.dataset.title
        })
      }
    }
  }
  const update=()=>{cancelAnimationFrame(frame);frame=requestAnimationFrame(label)}
  const observer=new MutationObserver(update)
  observer.observe(root,{childList:true,characterData:true,subtree:true})
  window.addEventListener('resize',update)
  update()
  return ()=>{observer.disconnect();cancelAnimationFrame(frame);window.removeEventListener('resize',update)}
}
