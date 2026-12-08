// The texts of the app in three languages. The Thai text is the key: it stands
// in the code where it is shown, and the API's error messages (Thai) are looked
// up here too. Coupons, shops and places are translated by the API (X-Lang).
import liff from '@line/liff';

export const LANGS = [
  ['th', 'ไทย'],
  ['en', 'English'],
  ['zh', '简体中文'],
];
const LOCALES = { th: 'th-TH', en: 'en-GB', zh: 'zh-CN' };
const STORE = 'lang'; // only once they chose one themselves

// The LINE app's language until they choose. Chinese of any kind reads
// simplified; a language we do not have gets English.
function appLang() {
  let tag = '';
  try {
    tag = liff.getAppLanguage();
  } catch {
    // an older LINE
  }
  const id = (tag || navigator.language || 'th').toLowerCase().split(/[-_]/)[0];
  return LOCALES[id] ? id : 'en';
}

function saved() {
  try {
    const id = localStorage.getItem(STORE);
    return LOCALES[id] ? id : null;
  } catch {
    return null;
  }
}

let current = saved() ?? appLang();

export const lang = () => current;
export const locale = () => LOCALES[current];

// showLang: the page itself says which language it is in (screen readers, fonts).
export function showLang() {
  document.documentElement.lang = current === 'zh' ? 'zh-Hans' : current;
  document.title = t('รับสิทธิ์');
}

export function setLang(id) {
  current = id;
  try {
    localStorage.setItem(STORE, id);
  } catch {
    // private mode: until the app is closed
  }
  showLang();
}

// t('เหลือ {n} ครั้ง', { n: 2 }). English: [one|more] by n. A text that is not
// here (a coupon's own) comes back as it is.
export function t(thai, vars = {}) {
  const found = current !== 'th' && Object.hasOwn(TEXTS, thai) ? TEXTS[thai][current === 'en' ? 0 : 1] : thai;
  return found
    .replace(/\[([^|\]]*)\|([^\]]*)\]/g, (_, one, more) => (String(vars.n) === '1' ? one : more))
    .replace(/\{(\w+)\}/g, (all, k) => vars[k] ?? all);
}

const TEXTS = {
  ', ': [', ', '、'],

  // general
  'กรุณารอสักครู่…': ['Please wait…', '请稍候…'],
  'กำลังโหลด…': ['Loading…', '加载中…'],
  'ระบบขัดข้อง ลองใหม่อีกครั้ง': ['Something went wrong. Please try again.', '系统出错，请重试。'],
  'เชื่อมต่อไม่ได้ ตรวจสอบอินเทอร์เน็ตแล้วลองใหม่': ['Can’t connect. Check your internet and try again.', '无法连接，请检查网络后重试。'],
  เกิดข้อผิดพลาด: ['Something went wrong', '出错了'],
  ลองใหม่: ['Try again', '重试'],
  ลองอีกครั้ง: ['Try again', '重试'],
  ปิด: ['Close', '关闭'],
  ยกเลิก: ['Cancel', '取消'],
  บันทึก: ['Save', '保存'],
  'กำลังบันทึก…': ['Saving…', '正在保存…'],
  ย่อรายละเอียด: ['Show less', '收起'],
  อ่านรายละเอียดทั้งหมด: ['Read all details', '查看全部详情'],
  '{n} วัน {time}': ['{n} [day|days] {time}', '{n} 天 {time}'],

  // menu and settings
  หน้าแรก: ['Home', '首页'],
  ค้นหา: ['Search', '搜索'],
  ใกล้ฉัน: ['Near me', '附近'],
  สิทธิ์ของฉัน: ['My coupons', '我的优惠券'],
  ดูสิทธิ์ของฉัน: ['See my coupons', '查看我的优惠券'],
  '‹ กลับ': ['‹ Back', '‹ 返回'],
  '‹ ผลการค้นหา': ['‹ Results', '‹ 搜索结果'],
  '‹ ใกล้ฉัน': ['‹ Near me', '‹ 附近'],
  '‹ คูปองทั้งหมด': ['‹ All coupons', '‹ 全部优惠券'],
  '‹ หน้าแรก': ['‹ Home', '‹ 首页'],
  '‹ สิทธิ์ของฉัน': ['‹ My coupons', '‹ 我的优惠券'],
  '‹ กลับไปที่คูปอง': ['‹ Back to coupon', '‹ 返回优惠券'],
  ตั้งค่า: ['Settings', '设置'],
  ภาษา: ['Language', '语言'],
  เบอร์ที่ยืนยัน: ['Verified number', '已验证号码'],
  จังหวัดของคุณ: ['Your province', '您所在的府'],
  ยังไม่ระบุ: ['Not set', '未设置'],
  ไม่ระบุ: ['Not specified', '不指定'],
  จังหวัดที่อยู่: ['Province you live in', '居住的府'],
  'เราใช้ดูว่าลูกค้าอยู่จังหวัดไหน เพื่อหาคูปองใกล้บ้านมาให้ ไม่เก็บตำแหน่ง GPS เปลี่ยนหรือลบได้ที่ปุ่มตั้งค่า': [
    'We use this to see which provinces our customers live in and find coupons close to home. No GPS location is stored. You can change or remove it in Settings.',
    '我们用它了解顾客居住的府，以便提供您家附近的优惠券。不会保存 GPS 位置，可在“设置”中更改或删除。',
  ],
  'ยินยอมรับข่าวโปรโมชั่นทาง LINE โดยดูจากจังหวัดที่อยู่ และสาขาหรือสถานที่ที่รับหรือใช้คูปอง (ไม่บังคับ)': [
    'I agree to receive promotions on LINE, based on the province I live in and the branches or places where I get or use coupons (optional)',
    '我同意通过 LINE 接收促销信息，依据为我居住的府，以及我领取或使用优惠券的分店或地点（可选）',
  ],
  คูปองใกล้ฉัน: ['Coupons near me', '附近优惠券'],
  'ใช้ตำแหน่งอยู่ · แตะเพื่อปิด': ['Using location · tap to turn off', '正在使用位置 · 点按关闭'],
  'ปิดอยู่ · แตะเพื่อเปิด': ['Off · tap to turn on', '已关闭 · 点按开启'],
  ออกจากระบบ: ['Log out', '退出登录'],
  'ออกจากระบบ?': ['Log out?', '退出登录？'],
  'ต้องยืนยันเบอร์โทรศัพท์ด้วยรหัส OTP อีกครั้งจึงจะใช้งานต่อได้ สิทธิ์ที่รับไว้แล้วยังอยู่ครบ': [
    'You will need to verify your phone number with an OTP again to continue. The coupons you already have are kept.',
    '再次使用时需重新用验证码验证手机号码。已领取的优惠券会全部保留。',
  ],

  // phone
  ยืนยันเบอร์โทรศัพท์: ['Verify your phone number', '验证手机号码'],
  'ยืนยันครั้งเดียว ใช้รับสิทธิ์ได้ทุกคูปอง และป้องกันการรับสิทธิ์ซ้ำ': [
    'Verify once to get any coupon. This also prevents duplicate claims.',
    '只需验证一次，即可领取所有优惠券，并防止重复领取。',
  ],
  เข้าสู่ระบบด้วยเบอร์โทรศัพท์: ['Log in with your phone number', '使用手机号码登录'],
  'เราจะส่งรหัส OTP ไปที่เบอร์นี้ สิทธิ์ที่รับไว้แล้วยังอยู่ครบ (เปลี่ยนเป็นเบอร์อื่นได้วันละ 2 ครั้ง)': [
    'We will send an OTP to this number. The coupons you already have are kept. (You can change to another number twice a day.)',
    '我们将向此号码发送验证码。已领取的优惠券会全部保留。（每天最多可更换 2 次号码）',
  ],
  เบอร์มือถือ: ['Thai mobile number', '泰国手机号码'],
  'ยินยอมให้เก็บและใช้เบอร์โทรศัพท์เพื่อยืนยันตัวตนและป้องกันการรับสิทธิ์ซ้ำ ตาม พ.ร.บ. คุ้มครองข้อมูลส่วนบุคคล': [
    'I agree to my phone number being stored and used to verify my identity and prevent duplicate claims, under Thailand’s Personal Data Protection Act (PDPA)',
    '我同意依据泰国《个人数据保护法》(PDPA) 保存并使用我的手机号码，用于验证身份及防止重复领取',
  ],
  'ขอรหัส OTP': ['Get OTP', '获取验证码'],
  'กำลังส่งรหัส…': ['Sending code…', '正在发送…'],
  กรุณายอมรับเงื่อนไขการใช้เบอร์โทรศัพท์ก่อน: ['Please agree to the use of your phone number first.', '请先同意手机号码的使用条款。'],
  'กรอกรหัส OTP': ['Enter the OTP', '输入验证码'],
  'ส่งรหัสไปที่ {to} แล้ว': ['Code sent to {to}', '验证码已发送至 {to}'],
  'ส่งรหัสใหม่ไปที่ {to} แล้ว': ['New code sent to {to}', '新验证码已发送至 {to}'],
  'กรอกรหัสล่าสุดที่ได้รับทาง SMS': ['Enter the latest code you received by SMS', '请输入最近收到的短信验证码'],
  'ขอรหัสใหม่ได้ใน {n} วินาที': ['Get a new code in {n} [second|seconds]', '{n} 秒后可重新获取'],
  ขอรหัสใหม่: ['Get a new code', '重新获取验证码'],
  ยืนยัน: ['Verify', '验证'],
  'กำลังตรวจสอบ…': ['Checking…', '正在验证…'],
  'เหลือ {n} ครั้ง': ['{n} [try|tries] left', '还剩 {n} 次'],
  เปลี่ยนเบอร์: ['Change number', '更换号码'],

  // coupon
  รับสิทธิ์: ['Get coupon', '领取优惠券'],
  เปิดรับสิทธิ์: ['Available now', '可领取'],
  'เร็วๆ นี้': ['Coming soon', '即将开始'],
  เต็มแล้ว: ['Fully claimed', '已领完'],
  ปิดแล้ว: ['Closed', '已结束'],
  รับแล้ว: ['Claimed', '已领取'],
  ยังไม่เปิดรับสิทธิ์: ['Not open yet', '尚未开始'],
  สิทธิ์เต็มแล้ว: ['Fully claimed', '已领完'],
  ปิดรับสิทธิ์แล้ว: ['Closed', '已结束'],
  เปิดรับสิทธิ์ใน: ['Opens in', '距离开始'],
  เปิดรับสิทธิ์แล้ว: ['Now open', '现已开始'],
  'เหลือ {n} สิทธิ์': ['{n} left', '剩余 {n} 张'],
  'เหลือ {n}': ['{n} left', '剩余 {n}'],
  'จาก {n}': ['of {n}', '共 {n} 张'],
  'เปิด {date}': ['Opens {date}', '{date} 开始'],
  'ปิด {date}': ['Closes {date}', '{date} 结束'],
  'ถึง {date}': ['Until {date}', '截至 {date}'],
  รายละเอียด: ['Details', '详情'],
  'ใช้ได้ที่ {places}': ['Valid at {places}', '适用于：{places}'],
  'สาขา{name}': ['{name} branch', '{name}分店'],
  ที่เลือก: ['selected', '所选'],
  'สาขา{name}เต็มแล้ว เลือกสาขาอื่นได้': ['The {name} branch is fully claimed. You can choose another one.', '{name}分店已领完，您可以选择其他分店。'],
  เลือกสาขา: ['Choose a branch', '选择分店'],
  เลือกสาขาเพื่อรับสิทธิ์: ['Choose a branch to continue', '请选择分店后领取'],
  เลือกสาขาที่จะใช้คูปอง: ['Choose the branch where you will use it', '选择使用优惠券的分店'],
  'คูปองใช้ได้เฉพาะสาขาที่เลือก เปลี่ยนสาขาภายหลังไม่ได้': [
    'The coupon works only at the branch you choose. It can’t be changed later.',
    '优惠券仅限所选分店使用，之后不可更改。',
  ],
  'ระบบจัดลำดับตามเวลาที่กด 1 บัญชี LINE รับได้ 1 สิทธิ์': ['First come, first served. One per LINE account.', '按点击时间先后领取，每个 LINE 账号限领 1 张。'],
  'กำลังรับสิทธิ์…': ['Getting your coupon…', '正在领取…'],
  'กำลังเข้าคิว…': ['Joining the queue…', '正在排队…'],

  // queue and result
  คิวของคุณ: ['Your queue number', '您的排队号'],
  อยู่ในคิวแล้ว: ['You are in the queue', '已进入排队'],
  'คิวที่ {n}': ['Queue no. {n}', '排队号 {n}'],
  'มีคิวก่อนหน้าคุณอีก {n} คิว': ['{n} [person|people] ahead of you', '您前面还有 {n} 人'],
  กำลังจัดสรรสิทธิ์ของสาขานี้ตามลำดับที่กด: ['Coupons of this branch are being given out in order', '正在按顺序发放该分店的优惠券'],
  'ถึงคิวของคุณแล้ว กำลังยืนยันสิทธิ์…': ['It’s your turn. Confirming your coupon…', '已轮到您，正在确认…'],
  'กรุณาอย่าปิดหน้านี้ ระบบกำลังจัดสรรสิทธิ์ตามลำดับคิว': [
    'Please keep this page open while coupons are given out in queue order',
    '正在按排队顺序发放，请勿关闭此页面',
  ],
  รับสิทธิ์สำเร็จ: ['You got the coupon', '领取成功'],
  ไม่สามารถรับสิทธิ์ได้: ['Couldn’t get this coupon', '无法领取'],
  'สิทธิ์ถูกเก็บไว้ใน "สิทธิ์ของฉัน" แล้ว ใช้สิทธิ์โดยเปิดหน้านั้นให้พนักงานที่ร้านกดยืนยัน': [
    'It is saved in “My coupons”. To use it, open it there at the shop and let the staff confirm.',
    '优惠券已存入“我的优惠券”。到店使用时请打开该页面，由店员确认。',
  ],
  'ขออภัย สิทธิ์ถูกรับครบตามจำนวนแล้ว ติดตามคูปองถัดไปได้เร็วๆ นี้': [
    'Sorry, all coupons have been claimed. More are coming soon.',
    '抱歉，优惠券已全部领完，敬请期待下一期。',
  ],
  'บอกจังหวัดของคุณ (ไม่บังคับ)': ['Tell us your province (optional)', '填写您所在的府（可选）'],
  ปิดหน้านี้: ['Close this page', '关闭此页面'],

  // my coupons
  พร้อมใช้: ['Ready to use', '可使用'],
  ใช้แล้ว: ['Used', '已使用'],
  หมดอายุ: ['Expired', '已过期'],
  'ใช้เมื่อ {date}': ['Used {date}', '使用时间 {date}'],
  'หมดอายุ {date}': ['Expired {date}', '过期时间 {date}'],
  'ใช้ได้ถึง {date}': ['Valid until {date}', '有效期至 {date}'],
  'รับเมื่อ {date}': ['Claimed {date}', '领取时间 {date}'],
  'สิทธิ์นี้หมดอายุเมื่อ {date}': ['This coupon expired on {date}', '此优惠券已于 {date} 过期'],
  ยังไม่มีสิทธิ์: ['No coupons yet', '暂无优惠券'],
  สิทธิ์ที่รับได้จะแสดงที่นี่: ['Coupons you get will appear here', '您领取的优惠券会显示在这里'],
  เมื่อสักครู่: ['just now', '刚刚'],
  '{n} นาทีที่แล้ว': ['{n} [minute|minutes] ago', '{n} 分钟前'],
  '{n} ชั่วโมงที่แล้ว': ['{n} [hour|hours] ago', '{n} 小时前'],
  '{n} วันที่แล้ว': ['{n} [day|days] ago', '{n} 天前'],
  'เวลาขณะนี้ {time}': ['Time now {time}', '当前时间 {time}'],
  รหัสคูปอง: ['Coupon code', '优惠码'],
  'รหัสคูปอง {code}': ['Coupon code {code}', '优惠码 {code}'],
  คัดลอก: ['Copy', '复制'],
  คัดลอกแล้ว: ['Copied', '已复制'],
  'คัดลอกไม่ได้ กดค้างที่รหัสเพื่อคัดลอก': ['Can’t copy. Press and hold the code to copy it.', '无法复制，请长按优惠码复制。'],
  ให้พนักงานกดยืนยันการใช้สิทธิ์: ['Let the staff confirm', '由店员确认使用'],
  'แสดงหน้านี้ที่ร้าน ให้พนักงานสแกนหรือกรอกรหัส แล้วให้พนักงานเป็นคนกดยืนยัน': [
    'Show this page at the shop. The staff will scan or type the code, then confirm on your phone. Please don’t confirm it yourself.',
    '到店后请出示此页面，由店员扫码或输入优惠码，并在您的手机上确认。请勿自行确认。',
  ],
  ยื่นโทรศัพท์ให้พนักงานกรอกรหัสยืนยัน: ['Please hand your phone to the staff', '请把手机交给店员'],

  // near me
  'ไม่เกิน 100 ม.': ['within 100 m', '100 米内'],
  '{n} ม.': ['{n} m', '{n} 米'],
  '{n} กม.': ['{n} km', '{n} 公里'],
  'ราว {distance}': ['about {distance}', '约 {distance}'],
  'ห่างจากคุณ {distance}': ['{distance} from you', '距您 {distance}'],
  '{n} คูปอง': ['{n} [coupon|coupons]', '{n} 张优惠券'],
  '{n} คูปองที่ใช้ได้ที่นี่': ['{n} [coupon|coupons] you can use here', '此处可用 {n} 张优惠券'],
  'กำลังหาตำแหน่งของคุณ…': ['Finding your location…', '正在获取您的位置…'],
  'กำลังหาตำแหน่ง…': ['Finding your location…', '正在获取位置…'],
  ไม่พบสถานที่นี้: ['No such place found', '未找到该地点'],
  เครื่องนี้หาตำแหน่งไม่ได้: ['This device can’t find its location', '此设备无法定位'],
  ยังไม่มีคูปองใกล้ฉันตอนนี้: ['No coupons near you right now', '附近暂无优惠券'],
  ดูคูปองทั้งหมด: ['See all coupons', '查看全部优惠券'],
  ตอนนี้คุณอยู่ที่ไหน: ['Where are you now?', '您现在在哪里？'],
  'มือถือให้ตำแหน่งมาไม่ละเอียด แตะเลือกสถานที่ที่คุณอยู่': ['Your phone’s location isn’t exact. Tap the place where you are.', '手机定位不够精确，请点选您所在的地点。'],
  ตอนนี้คุณยังไม่ได้อยู่ใกล้สถานที่ที่มีคูปอง: ['You are not near a place with coupons right now', '您目前不在有优惠券的地点附近'],
  'ไม่ได้อยู่ที่นี่ เลือกใหม่': ['Not here? Choose again', '不在这里？重新选择'],
  'อัปเดตตำแหน่งไม่สำเร็จ ยังใช้ตำแหน่งเดิมอยู่': ['Couldn’t update your location. Still using the last one.', '位置更新失败，仍使用之前的位置。'],
  อัปเดตตำแหน่ง: ['Update location', '更新位置'],
  'หาตำแหน่งไม่สำเร็จ ลองอีกครั้ง หรือเลือกสถานที่ด้านล่าง': ['Couldn’t find your location. Try again, or choose a place below.', '定位失败，请重试或从下方选择地点。'],
  'ยังไม่ได้อนุญาตให้ใช้ตำแหน่ง เราจึงซ่อนเมนูใกล้ฉันไว้': ['Location isn’t allowed, so the Near me menu is hidden.', '未允许使用位置，因此已隐藏“附近”菜单。'],
  'ถ้าอยากใช้ เปิดสิทธิ์ตำแหน่งของแอป LINE ในการตั้งค่ามือถือ แล้วกดลองอีกครั้ง หรือเปิดภายหลังได้ที่ปุ่มตั้งค่ามุมขวาบน': [
    'To use it, allow location for LINE in your phone’s settings, then tap Try again. You can also turn it on later with the settings button at the top right.',
    '如需使用，请在手机设置中允许 LINE 访问位置，然后点按“重试”。也可以稍后通过右上角的设置按钮开启。',
  ],
  ไปหน้าแรก: ['Go to Home', '前往首页'],
  'ดูคูปองที่ใช้ได้ในห้าง ย่าน หรือร้านที่คุณอยู่ตอนนี้': ['See coupons you can use in the mall, area or shop where you are now', '查看您所在商场、街区或店铺可用的优惠券'],
  ใช้ตำแหน่งของฉัน: ['Use my location', '使用我的位置'],
  ไม่ใช้ตำแหน่ง: ['Don’t use location', '不使用位置'],
  'มือถือของคุณเป็นผู้เทียบระยะ เราไม่ได้รับและไม่เก็บพิกัดของคุณ ถ้าไม่ใช้ตำแหน่ง เมนูนี้จะถูกซ่อน เปิดใหม่ได้ที่ปุ่มตั้งค่า': [
    'Distances are worked out on your phone. We never receive or store your location. If you don’t use location, this menu is hidden; you can turn it back on in Settings.',
    '距离由您的手机计算，我们不会接收或保存您的位置。如不使用位置，此菜单将被隐藏，可在“设置”中重新开启。',
  ],
  สถานที่อื่น: ['Other places', '其他地点'],
  สถานที่ใกล้ที่สุด: ['Nearest places', '最近的地点'],
  เลือกสถานที่: ['Choose a place', '选择地点'],
  ค้นหาสถานที่: ['Search places', '搜索地点'],
  ชื่อสถานที่หรือจังหวัด: ['Place or province', '地点或府名'],

  // home and lists; the titles admins usually give shelves
  คูปองชุดนี้ปิดรับแล้ว: ['These coupons have closed', '这组优惠券已结束'],
  ดูคูปองอื่น: ['See other coupons', '查看其他优惠券'],
  ยังไม่มีคูปองตอนนี้: ['No coupons right now', '暂无优惠券'],
  'แวะมาดูใหม่เร็วๆ นี้': ['Check back soon', '请稍后再来看看'],
  'ค้นหาคูปอง ร้าน หรือสิ่งที่อยากได้': ['Search coupons, shops and more', '搜索优惠券、店铺或想要的东西'],
  เลือกตามหมวดหมู่: ['Browse by category', '按类别浏览'],
  แคมเปญแนะนำ: ['Featured campaigns', '精选活动'],
  แคมเปญ: ['Campaigns', '主题活动'],
  ยอดนิยม: ['Most popular', '热门'],
  แนะนำสำหรับคุณ: ['For you', '为您推荐'],
  เปิดรับอยู่ตอนนี้: ['Available now', '正在进行'],
  ใกล้หมดเวลา: ['Ending soon', '即将结束'],
  มาใหม่: ['New', '最新'],

  // search
  ทั้งหมด: ['All', '全部'],
  อาหาร: ['Food', '美食'],
  เครื่องดื่ม: ['Drinks', '饮品'],
  ขนม: ['Desserts', '甜点'],
  'ความงาม / สปา': ['Beauty / Spa', '美容 / 水疗'],
  แฟชั่น: ['Fashion', '时尚'],
  ท่องเที่ยว: ['Travel', '旅游'],
  ไลฟ์สไตล์: ['Lifestyle', '生活方式'],
  'อื่นๆ': ['Other', '其他'],
  'เช่น นวด, กาแฟ, อยากผ่อนคลายหลังเลิกงาน': ['e.g. massage, coffee, spa', '例如：按摩、咖啡、水疗'],
  ค้นหาล่าสุด: ['Recent searches', '最近搜索'],
  ล้าง: ['Clear', '清除'],
  คนค้นหาบ่อย: ['Popular searches', '热门搜索'],
  กดค้นหาเพื่อดูผลทั้งหมด: ['Press search to see all results', '点按搜索查看全部结果'],
  'ค้นหาเป็น “{q}”': ['Showing results for “{q}”', '已搜索“{q}”'],
  'รวมคำที่เกี่ยวข้อง: {words}': ['Including related words: {words}', '包含相关词：{words}'],
  'ไม่รวม: {words}': ['Not including: {words}', '不包含：{words}'],
  เรียงคูปองส่วนลดขึ้นก่อน: ['Discounts shown first', '优先显示折扣优惠券'],
  '“{q}” หมายถึง': ['By “{q}” do you mean', '“{q}”是指'],
  'ยังไม่มีคูปองของ “{q}” ตอนนี้': ['No coupons from “{q}” right now', '暂无“{q}”的优惠券'],
  แสดงร้านแนวเดียวกันแทน: ['showing similar shops instead', '为您显示类似店铺'],
  'ยังค้นตามราคาไม่ได้ (“{q}”) จึงแสดงทุกราคา': ['Searching by price (“{q}”) isn’t possible yet, so all prices are shown', '暂不支持按价格搜索（“{q}”），因此显示所有价格'],
  'ไม่พบคูปองสำหรับ “{q}”': ['No coupons found for “{q}”', '未找到“{q}”的优惠券'],
  'ไม่พบคูปองที่ตรงกับ “{q}”': ['No exact match for “{q}”', '没有与“{q}”完全匹配的优惠券'],
  ไม่พบคูปองในหมวดนี้: ['No coupons found in this category', '此类别中未找到优惠券'],
  ยังไม่มีคูปองในหมวดนี้: ['No coupons in this category yet', '此类别暂无优惠券'],
  'ลองคำอื่น หรือดูคูปองยอดนิยมด้านล่าง': ['Try another word, or see the popular coupons below', '换个词试试，或查看下方的热门优惠券'],
  คูปองยอดนิยม: ['Popular coupons', '热门优惠券'],
  'แนะนำ {category} ยอดนิยม': ['Popular in {category}', '热门推荐：{category}'],
  ร้านแนวเดียวกัน: ['Similar shops', '类似店铺'],
  ที่ใกล้เคียง: ['Related', '相关推荐'],

  // bot check
  'โหลดระบบตรวจสอบไม่ได้ ตรวจสอบอินเทอร์เน็ตแล้วลองใหม่': ['Couldn’t load the security check. Check your internet and try again.', '无法加载安全验证，请检查网络后重试。'],
  'ยืนยันไม่สำเร็จ กรุณาลองใหม่': ['Verification failed. Please try again.', '验证失败，请重试。'],
  'อุปกรณ์นี้ไม่รองรับการยืนยัน กรุณาอัปเดตแอป LINE แล้วลองใหม่': ['This device doesn’t support the check. Update LINE and try again.', '此设备不支持验证，请更新 LINE 后重试。'],
  กรุณายืนยันว่าไม่ใช่บอท: ['Please confirm you are not a robot', '请确认您不是机器人'],
  แตะช่องด้านล่างเพื่อใช้งานต่อ: ['Tap the box below to continue', '点按下方方框以继续'],
  'ยืนยันว่าไม่ใช่บอทไม่สำเร็จ กรุณาลองใหม่': ['The robot check didn’t succeed. Please try again.', '机器人验证未通过，请重试。'],

  // the API's messages (apps/api/internal/httpapi), except those for staff
  'ยืนยันตัวตนกับ LINE ไม่สำเร็จ กรุณาเปิดลิงก์ใหม่': ['LINE sign-in failed. Please open the link again.', 'LINE 身份验证失败，请重新打开链接。'],
  'เชื่อมต่อ LINE ไม่ได้ชั่วคราว ลองใหม่อีกครั้ง': ['Can’t reach LINE right now. Please try again.', '暂时无法连接 LINE，请重试。'],
  กรุณาเข้าสู่ระบบใหม่: ['Please sign in again.', '请重新登录。'],
  เบอร์นี้ยืนยันไว้แล้ว: ['This number is already verified.', '此号码已验证。'],
  'เปลี่ยนเบอร์ได้วันละ 2 ครั้ง กรุณาลองใหม่พรุ่งนี้': ['You can change your number twice a day. Please try again tomorrow.', '每天最多可更换 2 次号码，请明天再试。'],
  กรุณายอมรับการเก็บข้อมูลเบอร์โทรศัพท์: ['Please agree to your phone number being stored.', '请同意保存您的手机号码。'],
  'กรุณากรอกเบอร์มือถือไทย 10 หลัก เช่น 0812345678': ['Please enter a 10-digit Thai mobile number, e.g. 0812345678.', '请输入 10 位泰国手机号码，例如 0812345678。'],
  'เบอร์นี้ถูกใช้ยืนยันกับบัญชี LINE อื่นแล้ว': ['This number is already verified with another LINE account.', '此号码已绑定其他 LINE 账号。'],
  กรุณารอสักครู่ก่อนขอรหัสใหม่: ['Please wait a moment before asking for a new code.', '请稍候再获取新验证码。'],
  'ขอรหัสเกินจำนวนที่กำหนดวันนี้ ลองใหม่พรุ่งนี้': ['Too many codes requested today. Try again tomorrow.', '今日获取次数已达上限，请明天再试。'],
  'ขอรหัสบ่อยเกินไป กรุณารอ 10 นาทีแล้วลองใหม่': ['Too many requests. Please wait 10 minutes and try again.', '获取过于频繁，请 10 分钟后再试。'],
  'ส่ง SMS ไม่สำเร็จ ลองใหม่อีกครั้ง': ['Couldn’t send the SMS. Please try again.', '短信发送失败，请重试。'],
  'รหัสหมดอายุ กรุณาขอรหัสใหม่': ['The code has expired. Please get a new one.', '验证码已过期，请重新获取。'],
  'กรอกผิดหลายครั้งเกินไป กรุณาขอรหัสใหม่': ['Too many wrong tries. Please get a new code.', '错误次数过多，请重新获取验证码。'],
  'ตรวจรหัสไม่สำเร็จชั่วคราว ลองใหม่อีกครั้ง': ['Couldn’t check the code right now. Please try again.', '暂时无法验证，请重试。'],
  รหัสไม่ถูกต้อง: ['Wrong code', '验证码错误'],
  'กรุณายืนยันว่าไม่ใช่บอท แล้วลองอีกครั้ง': ['Please confirm you are not a robot, then try again.', '请确认您不是机器人，然后重试。'],
  'ลองบ่อยเกินไป กรุณารอสักครู่': ['Too many tries. Please wait a moment.', '操作过于频繁，请稍候。'],
  'ตรวจสอบไม่ได้ชั่วคราว ลองใหม่อีกครั้ง': ['Can’t run the check right now. Please try again.', '暂时无法验证，请重试。'],
  ไม่รู้จักจังหวัดนี้: ['Unknown province.', '未知的府。'],
  ข้อมูลไม่ถูกต้อง: ['Invalid data.', '数据无效。'],
  'ค้นหาบ่อยเกินไป กรุณารอสักครู่': ['Too many searches. Please wait a moment.', '搜索过于频繁，请稍候。'],
  ไม่มีคูปองเปิดอยู่แล้ว: ['No coupons are open any more.', '已没有可领取的优惠券。'],
  ไม่พบสิทธิ์นี้: ['Coupon not found.', '未找到此优惠券。'],
  สิทธิ์นี้หมดอายุแล้ว: ['This coupon has expired.', '此优惠券已过期。'],
  ไม่พบคูปองนี้: ['Coupon not found.', '未找到此优惠券。'],
  กรุณายืนยันเบอร์โทรศัพท์ก่อนรับสิทธิ์: ['Please verify your phone number first.', '领取前请先验证手机号码。'],
  คูปองนี้ปิดรับแล้ว: ['This coupon has closed.', '此优惠券已结束。'],
  ยังไม่ถึงเวลาเปิดรับสิทธิ์: ['This coupon isn’t open yet.', '尚未到领取时间。'],
  กรุณาเลือกสาขา: ['Please choose a branch.', '请选择分店。'],

  // regions and provinces (apps/api/internal/httpapi/provinces.go)
  'กรุงเทพฯ และปริมณฑล': ['Bangkok and vicinity', '曼谷及周边'],
  ภาคกลาง: ['Central', '中部'],
  ภาคเหนือ: ['North', '北部'],
  ภาคตะวันออกเฉียงเหนือ: ['Northeast', '东北部'],
  ภาคตะวันออก: ['East', '东部'],
  ภาคตะวันตก: ['West', '西部'],
  ภาคใต้: ['South', '南部'],
  กรุงเทพมหานคร: ['Bangkok', '曼谷'],
  นครปฐม: ['Nakhon Pathom', '佛统'],
  นนทบุรี: ['Nonthaburi', '暖武里'],
  ปทุมธานี: ['Pathum Thani', '巴吞他尼'],
  สมุทรปราการ: ['Samut Prakan', '北榄'],
  สมุทรสาคร: ['Samut Sakhon', '龙仔厝'],
  กำแพงเพชร: ['Kamphaeng Phet', '甘烹碧'],
  ชัยนาท: ['Chai Nat', '猜纳'],
  นครนายก: ['Nakhon Nayok', '那空那育'],
  นครสวรรค์: ['Nakhon Sawan', '北榄坡'],
  พระนครศรีอยุธยา: ['Ayutthaya', '大城（阿瑜陀耶）'],
  พิจิตร: ['Phichit', '披集'],
  พิษณุโลก: ['Phitsanulok', '彭世洛'],
  เพชรบูรณ์: ['Phetchabun', '碧差汶'],
  ลพบุรี: ['Lopburi', '华富里'],
  สมุทรสงคราม: ['Samut Songkhram', '夜功'],
  สระบุรี: ['Saraburi', '沙拉武里'],
  สิงห์บุรี: ['Sing Buri', '信武里'],
  สุโขทัย: ['Sukhothai', '素可泰'],
  สุพรรณบุรี: ['Suphan Buri', '素攀武里'],
  อ่างทอง: ['Ang Thong', '红统'],
  อุทัยธานี: ['Uthai Thani', '乌泰他尼'],
  เชียงราย: ['Chiang Rai', '清莱'],
  เชียงใหม่: ['Chiang Mai', '清迈'],
  น่าน: ['Nan', '难府'],
  พะเยา: ['Phayao', '帕尧'],
  แพร่: ['Phrae', '帕府'],
  แม่ฮ่องสอน: ['Mae Hong Son', '夜丰颂'],
  ลำปาง: ['Lampang', '南邦'],
  ลำพูน: ['Lamphun', '南奔'],
  อุตรดิตถ์: ['Uttaradit', '程逸'],
  กาฬสินธุ์: ['Kalasin', '加拉信'],
  ขอนแก่น: ['Khon Kaen', '孔敬'],
  ชัยภูมิ: ['Chaiyaphum', '猜也蓬'],
  นครพนม: ['Nakhon Phanom', '那空帕农'],
  นครราชสีมา: ['Nakhon Ratchasima (Korat)', '呵叻'],
  บึงกาฬ: ['Bueng Kan', '汶干'],
  บุรีรัมย์: ['Buriram', '武里南'],
  มหาสารคาม: ['Maha Sarakham', '玛哈沙拉堪'],
  มุกดาหาร: ['Mukdahan', '穆达汉'],
  ยโสธร: ['Yasothon', '益梭通'],
  ร้อยเอ็ด: ['Roi Et', '黎逸'],
  เลย: ['Loei', '黎府'],
  ศรีสะเกษ: ['Sisaket', '四色菊'],
  สกลนคร: ['Sakon Nakhon', '色军'],
  สุรินทร์: ['Surin', '素林'],
  หนองคาย: ['Nong Khai', '廊开'],
  หนองบัวลำภู: ['Nong Bua Lamphu', '廊磨喃蒲'],
  อำนาจเจริญ: ['Amnat Charoen', '安纳乍能'],
  อุดรธานี: ['Udon Thani', '乌隆他尼'],
  อุบลราชธานี: ['Ubon Ratchathani', '乌汶'],
  จันทบุรี: ['Chanthaburi', '尖竹汶'],
  ฉะเชิงเทรา: ['Chachoengsao', '北柳'],
  ชลบุรี: ['Chonburi (Pattaya)', '春武里（芭提雅）'],
  ตราด: ['Trat', '达叻'],
  ปราจีนบุรี: ['Prachinburi', '巴真武里'],
  ระยอง: ['Rayong', '罗勇'],
  สระแก้ว: ['Sa Kaeo', '沙缴'],
  กาญจนบุรี: ['Kanchanaburi', '北碧'],
  ตาก: ['Tak', '达府'],
  ประจวบคีรีขันธ์: ['Prachuap Khiri Khan (Hua Hin)', '巴蜀（华欣）'],
  เพชรบุรี: ['Phetchaburi', '碧武里'],
  ราชบุรี: ['Ratchaburi', '叻丕'],
  กระบี่: ['Krabi', '甲米'],
  ชุมพร: ['Chumphon', '春蓬'],
  ตรัง: ['Trang', '董里'],
  นครศรีธรรมราช: ['Nakhon Si Thammarat', '洛坤'],
  นราธิวาส: ['Narathiwat', '陶公'],
  ปัตตานี: ['Pattani', '北大年'],
  พังงา: ['Phang Nga', '攀牙'],
  พัทลุง: ['Phatthalung', '博他仑'],
  ภูเก็ต: ['Phuket', '普吉'],
  ยะลา: ['Yala', '也拉'],
  ระนอง: ['Ranong', '拉廊'],
  สงขลา: ['Songkhla (Hat Yai)', '宋卡（合艾）'],
  สตูล: ['Satun', '沙敦'],
  สุราษฎร์ธานี: ['Surat Thani (Ko Samui)', '素叻他尼（苏梅岛）'],
};
