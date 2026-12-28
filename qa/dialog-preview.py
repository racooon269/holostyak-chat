# Windows Installer read-only preview. Private non-interactive desktop.
import ctypes as C,sys,struct,os,time
from ctypes import wintypes as W
from pathlib import Path
src=Path(sys.argv[1]).resolve();out=Path(sys.argv[2]).resolve()
out.mkdir(parents=True,exist_ok=(len(sys.argv)>3))
u=C.WinDLL('user32',use_last_error=True)
g=C.WinDLL('gdi32')
m=C.WinDLL('msi')
ptr=C.c_void_p
for f in [u.GetThreadDesktop,u.CreateDesktopW,u.GetDC,u.GetWindowDC,g.CreateCompatibleDC,g.CreateCompatibleBitmap,g.SelectObject,u.FindWindowW]:
 f.restype=ptr
def check(rc):
 if rc:raise OSError('MSI',rc)
def handle(h):
 if not h:raise C.WinError(C.get_last_error())
 return ptr(h)
if len(sys.argv)==3:
 import subprocess
 name='LocalInstallerTest'+str(os.getpid())
 temp=handle(u.CreateDesktopW(name,None,None,0,0x01ff,None))
 k=C.windll.kernel32
 class Startup(C.Structure):
  _fields_=[('size',W.DWORD),('res',ptr),('desktop',W.LPWSTR),('title',ptr),('rect',W.DWORD*7),('flags',W.DWORD),('show',W.WORD),('count',W.WORD),('reserved',ptr),('handles',ptr*3)]
 class Child(C.Structure):
  _fields_=[('proc',ptr),('thread',ptr),('pid',W.DWORD),('tid',W.DWORD)]
 si=Startup();si.size=C.sizeof(si);si.desktop=name
 pi=Child()
 cmd=C.create_unicode_buffer(subprocess.list2cmdline([sys.executable,'-I','-B','-X','utf8',str(Path(__file__).resolve()),str(src),str(out),'child']))
 if not k.CreateProcessW(sys.executable,cmd,None,None,False,0x08000000,None,None,C.byref(si),C.byref(pi)):raise C.WinError()
 if k.WaitForSingleObject(ptr(pi.proc),12000)!=0:raise Exception('stalled')
 rc=W.DWORD()
 k.GetExitCodeProcess(ptr(pi.proc),C.byref(rc))
 k.CloseHandle(ptr(pi.thread));k.CloseHandle(ptr(pi.proc));u.CloseDesktop(temp)
 print((out/'preview.log').read_text(encoding='utf-8'))
 sys.exit(rc.value)
sys.stdout=sys.stderr=(out/'preview.log').open('w',encoding='utf-8')
temp=handle(u.GetThreadDesktop(C.windll.kernel32.GetCurrentThreadId()))
db=W.UINT();ui=W.UINT()
check(m.MsiOpenDatabaseW(str(src),None,C.byref(db)))
try:
 for dlg in ['Welcome','UpdateChat','Success','Failure','Stopped']:
  check(m.MsiEnableUIPreview(db,C.byref(ui)))
  check(m.MsiPreviewDialogW(ui,dlg))
  message=W.MSG()
  start=time.monotonic()
  while time.monotonic()-start<.22:
   while u.PeekMessageW(C.byref(message),None,0,0,1):
    u.TranslateMessage(C.byref(message));u.DispatchMessageW(C.byref(message))
   time.sleep(.017)
  boxes=[]
  @C.WINFUNCTYPE(W.BOOL, W.HWND, W.LPARAM)
  def collect(hwnd,unused):
   pid=W.DWORD()
   u.GetWindowThreadProcessId(ptr(hwnd),C.byref(pid))
   if pid.value==os.getpid() and u.IsWindowVisible(ptr(hwnd)):
    txt=C.create_unicode_buffer(255)
    u.GetWindowTextW(ptr(hwnd),txt,len(txt))
    print("title",txt.value)
    if txt.value=='Холостяк. Чат 1.0':boxes.append(hwnd)
   return True
  u.EnumDesktopWindows(temp,collect,0)
  assert boxes
  h=handle(boxes[0])
  pid=W.DWORD()
  u.GetWindowThreadProcessId(h,C.byref(pid))
  assert pid.value==os.getpid()
  rect=W.RECT();u.GetWindowRect(h,C.byref(rect))
  w,ht=rect.right-rect.left,rect.bottom-rect.top
  print(dlg,w,ht)
  dc=handle(u.GetWindowDC(h))
  buf=handle(g.CreateCompatibleDC(dc));bmp=handle(g.CreateCompatibleBitmap(dc,w,ht))
  old=handle(g.SelectObject(buf,bmp))
  assert u.PrintWindow(h,buf,2)
  g.SelectObject(buf,old)
  info=struct.pack('<IiiHHIIiiII',40,w,ht,1,32,0,w*ht*4,2835,2835,0,0)
  data=C.create_string_buffer(w*ht*4)
  assert g.GetDIBits(buf,bmp,0,ht,data,info,0)==ht
  (out/(dlg+'.bmp')).write_bytes(struct.pack('<2sIHHI',b'BM',54+w*ht*4,0,0,54)+info+data.raw)
  g.DeleteObject(bmp);g.DeleteDC(buf);u.ReleaseDC(h,dc)
  m.MsiCloseHandle(ui);ui=W.UINT()
finally:
 if ui.value:m.MsiCloseHandle(ui)
 m.MsiCloseHandle(db)
