// Optional developer tool. The archive includes the generated PNG, ICO and .syso.
const sharp = require('sharp'), path = require('node:path'), fs = require('node:fs');
(async () => {
 const sizes=[16,24,32,48,64,128,256],header=Buffer.alloc(6+16*sizes.length);
 const imgs=[];let off=header.length;
 header.writeUInt16LE(1,2);header.writeUInt16LE(sizes.length,4);
 for(const [i,n] of sizes.entries()){
   const buf=await sharp(path.join(__dirname,'../web/badge.svg'),{density:720}).resize(n,n).png().toBuffer();
   fs.writeFileSync(path.join(__dirname,'icon'+n+'.png'),buf);
   const p=6+i*16;header[p]=header[p+1]=n%256;
   header.writeUInt16LE(1,p+4);header.writeUInt16LE(32,p+6);
   header.writeUInt32LE(buf.length,p+8);header.writeUInt32LE(off,p+12);
   imgs.push(buf);off+=buf.length
 }
 fs.writeFileSync(path.join(__dirname,'Chat.ico'),Buffer.concat([header,...imgs]));
})().catch(err=>{console.error(err);process.exitCode=1})
