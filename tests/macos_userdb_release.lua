rime_api = { get_user_data_dir = function() return "/tmp" end }
local cloud = dofile("platforms/macos/common/lua/cloud_pinyin_async.lua")
local released = {}
local function resource(name)
  return setmetatable({}, { __gc = function() released[name] = true end })
end
local processor = { memory = resource("memory") }
local translator = { main_translator = resource("translator") }
cloud.processor.fini(processor)
assert(released.memory, "user dictionary still referenced")
cloud.translator.fini(translator)
assert(released.translator, "auxiliary translator still referenced")
