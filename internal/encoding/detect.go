package encoding

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Candidate is one encoding the detector considered.
type Candidate struct {
	ID     ID
	Label  string
	Score  float64
	Sample []string
}

// Result is what the detector concluded.
type Result struct {
	Best       ID
	Confidence float64
	Candidates []Candidate
	ASCIIOnly  bool
	Reason     string
}

// Detect guesses the encoding of archive entry names. Pass only the names
// whose encoding is not already known: for ZIP that means entries without the
// UTF-8 flag and without an Info-ZIP Unicode Path field.
func Detect(names [][]byte) Result {
	var nonASCII [][]byte
	ascii := true
	allUTF8 := true
	for _, n := range names {
		if len(n) == 0 {
			continue
		}
		for _, b := range n {
			if b >= 0x80 {
				ascii = false
				nonASCII = append(nonASCII, n)
				break
			}
		}
		if !utf8.Valid(n) {
			allUTF8 = false
		}
	}
	if ascii || len(nonASCII) == 0 {
		return Result{
			Best:       UTF8,
			Confidence: 1,
			ASCIIOnly:  true,
			Reason:     "文件名只包含 ASCII 字符，不存在多字节编码问题",
			Candidates: []Candidate{{
				ID: UTF8, Label: "ASCII", Score: 1,
				Sample: sampleNames(nonASCII, UTF8),
			}},
		}
	}
	if allUTF8 {
		return Result{
			Best:       UTF8,
			Confidence: 1,
			Reason:     "原始字节是合法的 UTF-8",
			Candidates: []Candidate{{
				ID: UTF8, Label: Label(UTF8), Score: 1,
				Sample: sampleNames(nonASCII, UTF8),
			}},
		}
	}
	return rank(nonASCII)
}

// DetectLegacy ranks the legacy codecs without the ASCII and UTF-8 fast
// paths. Callers that may hold names which are valid UTF-8 by accident, such
// as GBK bytes in a folder, compare this result with the UTF-8 score.
func DetectLegacy(names [][]byte) Result {
	var nonASCII [][]byte
	for _, n := range names {
		if len(n) == 0 {
			continue
		}
		for _, b := range n {
			if b >= 0x80 {
				nonASCII = append(nonASCII, n)
				break
			}
		}
	}
	if len(nonASCII) == 0 {
		return Result{Best: UTF8, Confidence: 1, ASCIIOnly: true, Reason: "文件名只包含 ASCII 字符"}
	}
	return rank(nonASCII)
}

func rank(nonASCII [][]byte) Result {
	var candidates []Candidate
	for _, c := range Codecs() {
		switch c.ID {
		case Auto, Raw, UTF8:
			continue
		}
		score, samples := evaluate(c, nonASCII)
		candidates = append(candidates, Candidate{
			ID: c.ID, Label: c.Label, Score: score, Sample: samples,
		})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].Score > candidates[j].Score
	})
	if len(candidates) > 5 {
		candidates = candidates[:5]
	}
	best := candidates[0]
	second := 0.0
	for _, c := range candidates[1:] {
		if family(c.ID) != family(best.ID) {
			second = c.Score
			break
		}
	}
	margin := best.Score - second
	conf := 0.55 + margin*1.9
	conf *= clamp((best.Score-0.20)/0.62, 0, 1)
	conf = clamp(conf, 0, 1)
	// The margin can be large enough to clamp to 100% while the best
	// candidate's own quality is lower. Never show a confidence above the
	// score the candidate list shows for the same answer.
	conf = min(conf, best.Score)
	reason := "按可打印字符、常用字比例和乱码特征评分"
	if conf < 0.6 {
		reason = "候选编码得分接近，建议人工确认"
	}
	return Result{
		Best:       best.ID,
		Confidence: conf,
		Candidates: candidates,
		Reason:     reason,
	}
}

func evaluate(c Codec, names [][]byte) (float64, []string) {
	if len(names) > 400 {
		names = names[:400]
	}
	total, okCount := 0.0, 0.0
	var samples []string
	for _, raw := range names {
		s, ok := Decode(raw, c.ID)
		q := quality(s, c.ID)
		if !ok {
			q -= 0.35
		}
		total += clamp(q, 0, 1)
		if ok {
			okCount++
		}
		if len(samples) < 3 {
			samples = append(samples, s)
		}
	}
	if total == 0 {
		return 0, samples
	}
	score := total / float64(len(names))
	// A codec that cannot read many names is a poor explanation for all of them.
	score *= 0.7 + 0.3*(okCount/float64(len(names)))
	// Priors: the ZIP default is often wrong for Chinese archives, while
	// GB18030 and UTF-8 are the common right answers.
	switch c.ID {
	case GB18030:
		score += 0.03
	case GBK:
		score += 0.02
	case CP437:
		score -= 0.05
	case CP1252, ISO88591:
		score -= 0.02
	}
	return clamp(score, 0, 1), samples
}

// Score reports how much raw, decoded as id, looks like a real file name,
// and whether decoding round-trips back to the same bytes.
func Score(raw []byte, id ID) (float64, bool) {
	s, ok := Decode(raw, id)
	return quality(s, id), ok
}

func quality(s string, id ID) float64 {
	if s == "" {
		return 0.5
	}
	var total, bad, box, latinSupp, printable float64
	var han, commonHan, kana, hangul, latin float64
	for _, r := range s {
		switch {
		case r == '/' || r == '\\' || r == '.' || r == '-' || r == '_' || r == ' ':
			total++
			printable++
		case r == '\uFFFD':
			total++
			bad += 2
		case unicode.IsControl(r):
			total++
			bad++
		case unicode.Is(unicode.Co, r), unicode.Is(unicode.Cn, r):
			total++
			bad++
		case r >= 0x2500 && r <= 0x259F:
			total++
			box++
		case unicode.Is(unicode.Han, r):
			total++
			han++
			printable++
			if strings.ContainsRune(commonHanSet, r) {
				commonHan++
			}
		case unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r):
			total++
			kana++
			printable++
		case unicode.Is(unicode.Hangul, r):
			total++
			hangul++
			printable++
		case r >= 0x00A0 && r <= 0x00FF:
			total++
			latinSupp++
			printable++
		case r < 0x80:
			total++
			printable++
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				latin++
			}
		default:
			total++
			if unicode.IsPrint(r) {
				printable++
				latin++
			}
		}
	}
	if total == 0 {
		return 0.5
	}
	score := 0.35 + 0.20*(printable/total)
	commonRatio := 0.0
	if han > 0 {
		commonRatio = commonHan / han
		score += 0.30 * commonRatio
	}
	switch id {
	case ShiftJIS, EUCJP, ISO2022JP:
		if kana > 0 {
			score += 0.15
		}
	case EUCKR, CP949:
		if hangul > 0 {
			score += 0.15
		}
	case GB18030, GBK, GB2312, Big5, CP950:
		if han > 0 {
			score += 0.10
		}
	default:
		if latin > 0 && han == 0 {
			score += 0.05
		}
	}
	// Text made of rare ideographs is usually the product of decoding bytes
	// with the wrong Chinese encoding.
	if han > 0 && commonRatio < 0.35 {
		score -= (0.35 - commonRatio) * 1.2
	}
	score -= 0.45 * (bad / total)
	score -= 0.60 * (box / total)
	if han == 0 && hangul == 0 && kana == 0 {
		score -= 0.20 * (latinSupp / total)
	}
	switch {
	case strings.Contains(s, "锟斤拷"), strings.Contains(s, "ï¿½"):
		score -= 0.30
	case strings.Contains(s, "â€"), strings.Contains(s, "Ã¤"), strings.Contains(s, "Ã©"):
		score -= 0.22
	}
	return clamp(score, 0, 1)
}

// family groups encodings that decode the same bytes to the same text, so a
// superset does not look like a competing answer.
func family(id ID) string {
	switch id {
	case GB18030, GBK, GB2312:
		return "gb"
	case Big5, CP950:
		return "big5"
	case EUCKR, CP949:
		return "korean"
	case ShiftJIS, EUCJP, ISO2022JP:
		return "japanese"
	}
	return string(id)
}

func sampleNames(names [][]byte, id ID) []string {
	var out []string
	for _, raw := range names {
		if len(out) == 3 {
			break
		}
		s, _ := Decode(raw, id)
		out = append(out, s)
	}
	return out
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// commonHanSet holds characters frequent enough that a filename made of them
// looks like real Chinese text rather than the product of a wrong decoder.
// It mixes simplified and traditional forms so neither script is favoured.
const commonHanSet = `的一是不了人我在有他这为之大来以个中上们到说国和地也子时道出而要于就下得可你年生自会那后能对着事其里所去行过家十用发天如然作方成者多日都三小军二无同么经法当起与好看学进种将还分此心前面又定见只主没公从问很最重并物手应战向头文体政美相见被利什二等产或新己制身果加西斯月话合回特代内信表化老给世位次度门任常先海通教儿原东声提立及比员解水名真论处走义各入几口认条平系气题活尔更别打女变四神总何电数安少报才结反受目太量再感建务做接必场件计管期市直德资命山金指克许统区保至队形社便空决治展马科司五基眼书非则听白却界达光放强即像难且权思王象完设式色路记南品住告类求据程北边死张该交规万取拉格望觉术领共确传师观清今切院让识候带导争运笑飞风步改收根干造言联持组每济车亲极林服快办议往元英士证近失转夫令准布始怎呢存未远叫台单影具罗字爱击流备兵连调深商算质团集百需价花党华城石级整府离况亚请技际约示复病息究线似官火断精满支视消越器容照须九增研写称企八功吗包片史委乎查轻易早曾除农找装广显吧阿李标谈吃图念六引历首医局突专费号尽另周较注语仅考落青随选列武红响虽推势参希古众构房半节土投某案黑维革划敌致陈律足态护七兴派孩验责营星够章音跟志底站严巴例防族供效续施留讲型料终答紧黄绝奇察母京段依批群项故按河米围江织害斗双境客纪采举杀攻父苏密低朝友诉止细愿千值仍男钱破网热助倒育属坐帝限船脸职速刻乐否刚威毛状率甚独球般普怕弹校苦创假久错承印晚兰试股拿脑预谁益阳若哪微尼继送急血惊伤素药适波夜省初喜卫源食险待述陆习置居劳财环排福纳欢雷警获模充负云停木游龙树疑层冷洲冲射略范竟句室异激汉村哈策演简卡罪判担州静退既衣您宗积余痛检差富灵协角占配征修皮挥胜降阶审沉坚善妈刘读啊超免压银买皇养伊怀执副乱抗犯追帮宣佛岁航优怪香著田铁控税左右份穿艺背阵草脚概恶块顿敢守酒岛托央户烈洋哥索胡款靠评版宝座释景顾弟登货互付伯慢欧换闻危忙核暗姐介坏讨丽良序升监临亮露永呼味野架域沙掉括舰鱼杂误湾吉减编楚肯测败屋跑梦散温困剑渐封救贵枪缺楼县尚毫移娘朋画班智亦耳恩短掌恐遗固席松秘谢鲁遇康虑幸均销钟诗藏赶剧票损忽巨炮旧端探湖录叶春乡附吸予礼港雨呀板庭妇归睛饭额含顺输摇招婚脱补谓督毒油疗旅泽材灭逐莫笔亡鲜词圣择寻厂睡博勒烟授诺伦岸奥唐卖俄炸载洛健堂旁宫喝借君禁阴园谋宋避抓荣姑孙逃牙束跳顶玉镇雪午练迫爷篇肉嘴馆遍凡础洞卷坦牛宁纸诸训私庄祖丝翻暴森塔默握戏隐熟骨访弱蒙歌店鬼软典欲萨伙遭盘爸扩盖弄雄稳忘亿刺拥徒姆杨齐赛趣曲刀床迎冰虚玩析窗醒妻透购替塞努休虎扬途侵刑绿兄迅套贸毕唯谷轮库迹尤竞街促延震弃甲伟麻川申缓潜闪售灯针哲络抵朱埃抱鼓植纯夏忍页杰筑折郑贝尊吴秀混臣雅振染盛怒舞圆搞狂措姓残秋培迷诚宽宇猛摆梅毁伸摩盟末乃悲拍丁赵硬麦蒋操耶阻订彩抽赞魔纷沿喊违妹浪汇币丰蓝殊献桌啦瓦莱援译夺汽烧距裁偏符勇触课敬哭懂墙袭召罚侠厅拜巧侧韩冒债曼融惯享戴童犹乘挂奖绍厚纵障讯涉彻刊丈爆乌役描洗玛患妙镜唱烦签仙彼弗症仿倾牌陷鸟轰咱菜闭奋庆撤泪茶疾缘播朗杜奶季丹狗尾仪偷奔珠虫驻孔宜艾桥淡翼恨繁寒伴叹旦愈潮粮缩罢聚径恰挑袋灰捕徐珍幕映裂泰隔启尖忠累炎暂估泛荒偿横拒瑞忆孤鼻闹羊呆厉衡胞零穷舍码赫婆魂灾洪腿胆津俗辩胸晓劲贫仁偶辑邦恢赖圈摸仰润堆碰艇稍迟辆废净凶署壁御奉旋冬矿抬蛋晨伏吹鸡倍糊秦盾杯租骑乏隆诊奴摄丧污渡旗甘耐凭扎抢绪粗肩梁幻菲皆碎宙叔岩荡综爬荷悉蒂返井壮薄悄扫敏碍殖详迪矛霍允幅撒剩凯颗骂赏液番箱贴漫酸郎腰舒眉忧浮辛恋餐吓挺励辞艘键伍峰尺昨黎辈贯侦滑券崇扰宪绕趋慈乔阅汗枝拖墨胁插箭腊粉泥氏彭拔骗凤慧媒佩愤扑龄驱惜豪掩兼跃尸肃帕驶堡届欣惠册储飘桑闲惨洁踪勃宾频仇磨递邪撞拟滚奏巡颜剂绩贡疯坡瞧截燃焦殿伪柳锁逼颇昏劝呈搜勤戒驾漂饮曹朵仔柔俩孟腐幼践籍牧凉牲佳娜浓芳稿竹腹跌逻垂遵脉貌柏狱猜怜惑陶兽帐饰贷昌叙躺钢沟寄扶铺邓寿惧询汤盗肥尝匆辉奈扣廷澳嘛董迁凝慰厌脏腾幽怨鞋丢埋泉涌辖躲雷屈旨摸這個們來時說會後裡為與國學對開關點麼樣進還種將發現實際問題應該經濟產業業務資訊網路電腦檔案資料處理系統設定選擇開始結束確定取消錯誤成功失敗機會關係環境內容機構歷史發展階段計畫品質標準價格價值市場企業政府社會文化教育醫療健康安全風險管理策略競爭優勢創新科技傳統現代國際全球區域地方世界觀光旅遊美食藝術音樂電影書籍閱讀寫作語言文字圖像影音視訊媒體新聞報導廣告行銷銷售購買消費服務客戶使用者需求功能設計開發測試上線版本更新維護備份還原檔案資料夾路徑名稱變更重新命名解壓縮壓縮檔密碼加密安全性權限時間日期屬性符號特殊字元亂碼編碼轉換偵測預覽清單列表詳細資訊說明明確預設建議最佳選擇操作執行完成進度取消確認關閉開啟儲存另存新檔匯出匯入分享下載上傳複製貼上剪下復原重做搜尋尋找取代篩選排序分類群組標籤註解備註提醒通知訊息錯誤警告成功失敗載入讀取寫入刪除新增修改編輯檢視說明協助關於設定偏好選項進階一般外觀主題深色淺色語言地區格式時間日期數字單位貨幣鍵盤滑鼠觸控螢幕視窗全螢幕縮放比例解析度效能速度記憶體儲存空間硬碟網路連線離線線上同步備份還原更新升級安裝移除解除安裝版權授權條款隱私權政策服務條款聯絡我們支援說明文件教學指南範例範本工具程式應用程式軟體硬體裝置設備手機平板電腦筆記型桌上型伺服器雲端本機遠端連線安全加密解密金鑰憑證簽章驗證授權帳號密碼登入登出註冊會員使用者管理員權限角色群組團隊協作共享編輯留言評論按讚分享追蹤訂閱通知設定個人資料大頭貼照片圖片影片音樂聲音檔案文件簡報試算表表格資料庫查詢報表圖表分析統計數字資料數據資訊知識經驗學習課程教學練習測驗考試證照認證學位學校老師學生課程教材作業報告論文研究實驗結果結論建議未來方向目標願景使命價值觀文化制度流程規範標準程序步驟方法技巧策略計畫執行檢討改進優化提升效率品質成本時間人力資源財務會計預算收入支出利潤投資報酬風險評估決策分析市場調查客戶需求產品服務品牌形象廣告宣傳促銷活動通路銷售業績目標達成成長發展擴張合作夥伴供應商競爭對手優勢劣勢機會威脅分析策略執行監控評估調整修正改善創新創意設計使用者經驗介面互動功能效能安全穩定可靠相容性擴充性維護性測試部署上線版本控制原始碼程式碼開發環境工具框架函式庫應用介面資料格式檔案系統作業系統平台裝置支援語言編碼字元集轉換解碼編碼錯誤例外除錯記錄日誌監控警示備份復原災難復原持續營運資訊安全防火牆病毒惡意軟體釣魚攻擊防護加密解密驗證授權存取控制身分識別單一登入多因素驗證`
