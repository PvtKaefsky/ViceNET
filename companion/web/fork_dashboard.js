'use strict';
(()=>{
const quoteNames=h=>String(h??'').replace(/ on\w+="[^"]*"/g,a=>a.replace(/&#92;/g,'&#92;&#92;').replace(/&#39;/g,'\\&#39;').replace(/\r/g,'\\r').replace(/\n/g,'\\n'));
const inner=Object.getOwnPropertyDescriptor(Element.prototype,'innerHTML'),insert=Element.prototype.insertAdjacentHTML;
Object.defineProperty(Element.prototype,'innerHTML',{...inner,set(h){inner.set.call(this,quoteNames(h))}});
Element.prototype.insertAdjacentHTML=function(where,h){insert.call(this,where,quoteNames(h))};
})();
