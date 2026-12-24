// น้องตั๋ว of each province, for near me. Always beside the name of the province,
// so it is hidden from screen readers. Too detailed to be read below 60 px.

const FILES = import.meta.glob('./province/*.svg', { eager: true, query: '?url', import: 'default' });

// By the name the API gives a place: provinces.go. With the colour of the ticket's face.
const PICTURES = {
  เชียงใหม่: ['chiangmai', '#ffaac3'],
  กรุงเทพมหานคร: ['bangkok', '#ff756e'],
  ภูเก็ต: ['phuket', '#75d9f7'],
  จันทบุรี: ['chanthaburi', '#ffdb6a'],
  นครราชสีมา: ['korat', '#ffc087'],
  พระนครศรีอยุธยา: ['ayutthaya', '#ff9f85'],
  นครปฐม: ['nakhonpathom', '#63dfbc'],
  นนทบุรี: ['nonthaburi', '#ffba79'],
  ปทุมธานี: ['pathumthani', '#ff99bb'],
  สมุทรปราการ: ['samutprakan', '#81ccff'],
  สมุทรสาคร: ['samutsakhon', '#60dfe6'],
  กำแพงเพชร: ['kamphaengphet', '#ffdb57'],
  ชัยนาท: ['chainat', '#63dfbc'],
  นครนายก: ['nakhonnayok', '#81ccff'],
  นครสวรรค์: ['nakhonsawan', '#ff9174'],
  พิจิตร: ['phichit', '#a7e362'],
  พิษณุโลก: ['phitsanulok', '#bba5ff'],
  เพชรบูรณ์: ['phetchabun', '#63dfbc'],
  ลพบุรี: ['lopburi', '#ffba79'],
  สมุทรสงคราม: ['samutsongkhram', '#81ccff'],
  สระบุรี: ['saraburi', '#ffdb57'],
  สิงห์บุรี: ['singburi', '#60dfe6'],
  สุโขทัย: ['sukhothai', '#96abff'],
  สุพรรณบุรี: ['suphanburi', '#ffdb57'],
  อ่างทอง: ['angthong', '#ffba79'],
  อุทัยธานี: ['uthaithani', '#a7e362'],
  เชียงราย: ['chiangrai', '#a7e362'],
  น่าน: ['nan', '#bba5ff'],
  พะเยา: ['phayao', '#81ccff'],
  แพร่: ['phrae', '#96abff'],
  แม่ฮ่องสอน: ['maehongson', '#63dfbc'],
  ลำปาง: ['lampang', '#ffba79'],
  ลำพูน: ['lamphun', '#ffdb57'],
  อุตรดิตถ์: ['uttaradit', '#ff9174'],
  กาฬสินธุ์: ['kalasin', '#a7e362'],
  ขอนแก่น: ['khonkaen', '#ffdb57'],
  ชัยภูมิ: ['chaiyaphum', '#ff99bb'],
  นครพนม: ['nakhonphanom', '#81ccff'],
  บึงกาฬ: ['buengkan', '#ffba79'],
  บุรีรัมย์: ['buriram', '#96abff'],
  มหาสารคาม: ['mahasarakham', '#bba5ff'],
  มุกดาหาร: ['mukdahan', '#81ccff'],
  ยโสธร: ['yasothon', '#ff9174'],
  ร้อยเอ็ด: ['roiet', '#60dfe6'],
  เลย: ['loei', '#bba5ff'],
  ศรีสะเกษ: ['sisaket', '#96abff'],
  สกลนคร: ['sakonnakhon', '#96abff'],
  สุรินทร์: ['surin', '#81ccff'],
  หนองคาย: ['nongkhai', '#60dfe6'],
  หนองบัวลำภู: ['nongbualamphu', '#bba5ff'],
  อำนาจเจริญ: ['amnatcharoen', '#63dfbc'],
  อุดรธานี: ['udonthani', '#ff9174'],
  อุบลราชธานี: ['ubonratchathani', '#ffdb57'],
  ฉะเชิงเทรา: ['chachoengsao', '#63dfbc'],
  ชลบุรี: ['chonburi', '#81ccff'],
  ตราด: ['trat', '#60dfe6'],
  ปราจีนบุรี: ['prachinburi', '#a7e362'],
  ระยอง: ['rayong', '#bba5ff'],
  สระแก้ว: ['sakaeo', '#ffba79'],
  กาญจนบุรี: ['kanchanaburi', '#81ccff'],
  ตาก: ['tak', '#60dfe6'],
  ประจวบคีรีขันธ์: ['prachuap', '#ffdb57'],
  เพชรบุรี: ['phetchaburi', '#ffba79'],
  ราชบุรี: ['ratchaburi', '#ff9174'],
  กระบี่: ['krabi', '#60dfe6'],
  ชุมพร: ['chumphon', '#ffba79'],
  ตรัง: ['trang', '#81ccff'],
  นครศรีธรรมราช: ['nakhonsithammarat', '#bba5ff'],
  นราธิวาส: ['narathiwat', '#ff9174'],
  ปัตตานี: ['pattani', '#96abff'],
  พังงา: ['phangnga', '#60dfe6'],
  พัทลุง: ['phatthalung', '#ff99bb'],
  ยะลา: ['yala', '#a7e362'],
  ระนอง: ['ranong', '#81ccff'],
  สงขลา: ['songkhla', '#ffdb57'],
  สตูล: ['satun', '#bba5ff'],
  สุราษฎร์ธานี: ['suratthani', '#63dfbc'],
};

// null where the province has no picture, or a place has no province.
export function provinceMascot(name) {
  const src = Object.hasOwn(PICTURES, name) && FILES[`./province/${PICTURES[name][0]}.svg`];
  if (!src) return null;
  const img = document.createElement('img');
  img.className = 'province-pic';
  img.alt = '';
  img.width = img.height = 84;
  img.loading = 'lazy';
  img.src = src;
  return img;
}

// What is written on each of these colours: the same hue (brown on yellow, where
// it would be olive), dark enough to read
// (5:1 on the face, 4.5:1 on a tab that is not chosen).
const INKS = {
  '#ffaac3': '#8a0246',
  '#ff756e': '#61010a',
  '#75d9f7': '#005366',
  '#ffdb6a': '#7a4300',
  '#ffc087': '#744206',
  '#ff9f85': '#781d00',
  '#63dfbc': '#005845',
  '#ffba79': '#704001',
  '#ff99bb': '#7f0543',
  '#81ccff': '#024d73',
  '#60dfe6': '#04585c',
  '#ffdb57': '#7a4300',
  '#ff9174': '#701900',
  '#a7e362': '#3a5b02',
  '#bba5ff': '#4a1d8e',
  '#96abff': '#252994',
};

// The colour of its face and the ink on it. null where there is no picture.
export function provinceColours(name) {
  if (!Object.hasOwn(PICTURES, name)) return null;
  const face = PICTURES[name][1];
  return { face, ink: INKS[face] };
}
